package main

import (
	"context"
	"fmt"
	"os"
	"pkg"
	"pkg/failure"
	"pkg/parameter"
	"time"
	tsdomain "tsubaki/domain"
	db "yaotose/internal/db/sqlc"
	"yaotose/internal/domain"
	"yaotose/internal/httpy"
	"yaotose/internal/rules"

	ssmconf "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/ssm"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
	"github.com/twmb/franz-go/pkg/kgo"
)

type SubDependencies struct {
	secretKey domain.SecretKeyLoader
	currency  domain.CurrencyLoader
}

type Yaotose struct {
	p   *pkg.Options
	sub *SubDependencies
}

func NewYaotose(p *pkg.Options, sub *SubDependencies) *Yaotose {
	return &Yaotose{
		p:   p,
		sub: sub,
	}
}

func main() {
	ctx := context.Background()

	c, err := ssmconf.LoadDefaultConfig(ctx)
	if err != nil {
		err = failure.Wrap("yaotose.aws.config.load", err)
		panic(fmt.Errorf("failed to load AWS SDK config: %w", err))
	}

	ssmClient := ssm.NewFromConfig(c)

	environment := os.Getenv("ENVIRONMENT")
	if environment == "" {
		err := failure.EmptyValue("ENVIRONMENT")
		err = failure.Wrap("yaotose.config.environment.variable.fetch", err)
		panic(fmt.Errorf("failed to read required ENVIRONMENT variable: %w", err))
	}

	currentOperation, err := parameter.NewOperation(parameter.Yaotose, parameter.Env(environment))
	if err != nil {
		err = failure.Wrap("yaotose.parameter.operation.create", err)
		panic(fmt.Errorf("failed to create SSM parameter operation: %w", err))
	}

	databaseURL, err := currentOperation.FetchParameter(ssmClient, ctx, parameter.ParamFetch{
		Name:       currentOperation.FormatParameter("DATABASE_URL"),
		Decryption: true,
	})
	if err != nil {
		err = failure.Wrap("yaotose.parameter.database.url.fetch", err)
		panic(fmt.Errorf("failed to fetch DATABASE_URL from SSM: %w", err))
	}

	redisAddr, err := currentOperation.FetchParameter(ssmClient, ctx, parameter.ParamFetch{
		Name:       currentOperation.FormatParameter("REDIS_ADDR"),
		Decryption: false,
	})
	if err != nil {
		err = failure.Wrap("yaotose.parameter.redis.address.fetch", err)
		panic(fmt.Errorf("failed to fetch REDIS_ADDR from SSM: %w", err))
	}

	redisPass, err := currentOperation.FetchParameter(ssmClient, ctx, parameter.ParamFetch{
		Name:       currentOperation.FormatParameter("REDIS_PASSWORD"),
		Decryption: true,
	})
	if err != nil {
		err = failure.Wrap("yaotose.parameter.redis.password.fetch", err)
		panic(fmt.Errorf("failed to fetch REDIS_PASSWORD from SSM: %w", err))
	}

	kafkaAddr, err := currentOperation.FetchParameter(ssmClient, ctx, parameter.ParamFetch{
		Name:       currentOperation.FormatParameter("KAFKA_ADDR"),
		Decryption: false,
	})
	if err != nil {
		err = failure.Wrap("yaotose.parameter.kafka.address.fetch", err)
		panic(fmt.Errorf("failed to fetch KAFKA_ADDR from SSM: %w", err))
	}

	conf, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		err = failure.Wrap("yaotose.database.pool.config.parse", err)
		panic(fmt.Errorf("failed to parse database pool config: %w", err))
	}

	pool, err := pgxpool.NewWithConfig(ctx, conf)
	if err != nil {
		err = failure.Wrap("yaotose.database.pool.connection.create", err)
		panic(fmt.Errorf("failed to create database connection pool: %w", err))
	}
	defer pool.Close()

	redisClient := redis.NewClient(&redis.Options{
		Addr:            redisAddr,
		Password:        redisPass,
		MaxRetries:      1,
		MinRetryBackoff: 1 * time.Millisecond,
		MaxRetryBackoff: 2 * time.Millisecond,

		MinIdleConns:     5,
		PipelinePoolSize: 30,
		MaxIdleConns:     10,

		DialTimeout:  5 * time.Second,
		ReadTimeout:  8 * time.Millisecond,
		WriteTimeout: 8 * time.Millisecond,
		PoolTimeout:  3 * time.Millisecond,
	})

	kafkaClient, err := kgo.NewClient(
		kgo.SeedBrokers(kafkaAddr),
	)
	if err != nil {
		err = failure.Wrap("yaotose.kafka.client.create", err)
		panic(fmt.Errorf("failed to create Kafka client: %w", err))
	}

	y := NewYaotose(&pkg.Options{
		Pool:  pool,
		Redis: redisClient,
		Kafka: kafkaClient,
	}, &SubDependencies{
		secretKey: &tsdomain.RerollStore{},
		currency:  &tsdomain.CurrencyStore{},
	})

	os.Exit(y.Run(context.Background()))
}

// start first with postgres, redis, go-cel, kafka in finale
func (y *Yaotose) Run(ctx context.Context) int {

	queries := db.New(y.p.Pool)

	goCelEng, err := rules.NewEngine()
	if err != nil {
		err = failure.Wrap("yaotose.cel.engine.create", err)
		panic(fmt.Errorf("failed to create CEL engine: %w", err))
	}

	ya := httpy.New(y.sub.secretKey, y.p.Redis, queries, y.p.Pool, goCelEng, y.p.Kafka, y.sub.currency)

	r := chi.NewRouter()

	r.Group(func(r chi.Router) {
		r.Route("/yaotose", func(r chi.Router) {
			r.Post("/incoming", ya.IncomingTransaction)
		})
	})

	return 0
}
