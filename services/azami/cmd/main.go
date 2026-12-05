package cmd

import (
	"azami/internal/consumer"
	db "azami/internal/db/sqlc"
	"azami/internal/decision"
	"azami/internal/httpa"
	"context"
	"fmt"
	"os"
	"pkg"
	"pkg/failure"
	"pkg/parameter"
	"time"

	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/ssm"
	"github.com/go-chi/chi/middleware"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
	"github.com/twmb/franz-go/pkg/kgo"
)

type Azami struct {
	p *pkg.Options
}

func NewAzami(p *pkg.Options) *Azami {
	return &Azami{
		p: p,
	}
}

func main() {
	ctx := context.Background()

	awsConf, err := config.LoadDefaultConfig(ctx)
	if err != nil {
		err = failure.Wrap("azami.aws.config.load", err)
		panic(fmt.Errorf("failed to load AWS SDK config: %w", err))
	}

	ssmClient := ssm.NewFromConfig(awsConf)

	env := parameter.Staging
	if environ := os.Getenv("ENVIRONMENT"); environ != "" {
		env = parameter.Env(environ)
	}

	currentOperation, err := parameter.NewOperation(parameter.Main, env)
	if err != nil {
		err = failure.Wrap("azami.parameter.current.operation.create", err)
		panic(fmt.Errorf("failed to create SSM parameter operation: %w", err))
	}

	databaseUrl, err := currentOperation.FetchParameter(ssmClient, ctx, parameter.ParamFetch{
		Name:       currentOperation.FormatParameter("DATABASE_URL"),
		Decryption: true,
	})
	if err != nil {
		err = failure.Wrap("azami.parameter.database.url.fetch", err)
		panic(fmt.Errorf("failed to fetch DATABASE_URL from SSM: %w", err))
	}
	redisAddr, err := currentOperation.FetchParameter(ssmClient, ctx, parameter.ParamFetch{
		Name:       currentOperation.FormatParameter("REDIS_ADDR"),
		Decryption: false,
	})
	if err != nil {
		err = failure.Wrap("azami.parameter.redis.address.fetch", err)
		panic(fmt.Errorf("failed to fetch REDIS_ADDR from SSM: %w", err))
	}
	redisPassword, err := currentOperation.FetchParameter(ssmClient, ctx, parameter.ParamFetch{
		Name:       currentOperation.FormatParameter("REDIS_PASSWORD"),
		Decryption: true,
	})
	if err != nil {
		err = failure.Wrap("azami.parameter.redis.password.fetch", err)
		panic(fmt.Errorf("failed to fetch REDIS_PASSWORD from SSM: %w", err))
	}
	kafkaAddr, err := currentOperation.FetchParameter(ssmClient, ctx, parameter.ParamFetch{
		Name:       currentOperation.FormatParameter("KAFKA_ADDR"),
		Decryption: false,
	})
	if err != nil {
		err = failure.Wrap("azami.parameter.kafka.address.fetch", err)
		panic(fmt.Errorf("failed to fetch KAFKA_ADDR from SSM: %w", err))
	}

	kafkaClient, err := kgo.NewClient(
		kgo.DisableAutoCommit(),
		kgo.SeedBrokers(kafkaAddr),
	)
	if err != nil {
		err = failure.Wrap("azami.kafka.client.create", err)
		panic(fmt.Errorf("failed to create Kafka client: %w", err))
	}

	redisClient := redis.NewClient(&redis.Options{
		Addr:     redisAddr,
		Password: redisPassword,
	})

	poolConf, err := pgxpool.ParseConfig(databaseUrl)
	if err != nil {
		err = failure.Wrap("azami.database.pool.config.parse", err)
		panic(fmt.Errorf("failed to parse database pool config: %w", err))
	}

	pool, err := pgxpool.NewWithConfig(ctx, poolConf)
	if err != nil {
		err = failure.Wrap("azami.database.pool.connection.create", err)
		panic(fmt.Errorf("failed to create database connection pool: %w", err))
	}

	a := NewAzami(&pkg.Options{
		Pool:  pool,
		Kafka: kafkaClient,
		Redis: redisClient,
	})

	os.Exit(a.Run(ctx))
}

func (a *Azami) Run(ctx context.Context) int {

	queries := db.New(a.p.Pool)

	azami := httpa.New(queries)
	consumer := consumer.New(a.p.Kafka)
	decision := decision.New(queries, a.p.Redis)

	go func() {
		for {
			err := consumer.CasesClosedPoll()
			if err != nil {
				time.Sleep(1 * time.Second)
				continue
			}
		}
	}()

	r := chi.NewRouter()

	r.Use(middleware.Recoverer)
	r.Group(func(r chi.Router) {
		r.Route("/azami", func(r chi.Router) {
			r.Post("/poll", azami.CasesClosedHandler)
			r.Post("/approve", decision.Approve)
			r.Post("/refuse", decision.Refuse)
		})
	})

	return 0
}
