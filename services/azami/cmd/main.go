package cmd

import (
	"azami/internal/consumer"
	db "azami/internal/db/sqlc"
	"azami/internal/decision"
	"azami/internal/httpa"
	"context"
	"fmt"
	"log/slog"
	"os"
	"pkg/errlog"
	"pkg/failure"
	"pkg/logger"
	"pkg/parameter"
	"time"

	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/ssm"
	"github.com/go-chi/chi/middleware"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
	"github.com/twmb/franz-go/pkg/kgo"
	"go.opentelemetry.io/otel"
)

func main() {
	os.Exit(start())
}

func start() int {
	ctx := context.Background()
	log := logger.NewLogger("azami/cmd")
	log = slog.With(slog.String("op", "azami.main"))
	ctx = logger.SetLogger(ctx, log)

	tracer := otel.Tracer("azami/cmd")
	rootCtx, rootSpan := tracer.Start(ctx, "main.start")
	defer rootSpan.End()

	awsConf, err := config.LoadDefaultConfig(rootCtx)
	if err != nil {
		err = failure.Wrap("azami.aws.config.load", err)
		errlog.Internal(rootCtx, nil, "config_load", failure.InternalGeneralError, err)
		return 1
	}

	ssmClient := ssm.NewFromConfig(awsConf)

	envCtx, envSpan := tracer.Start(rootCtx, "main.environment.variable.fetch")
	defer envSpan.End()

	env := parameter.Staging
	if environ := os.Getenv("ENVIRONMENT"); environ != "" {
		env = parameter.Env(environ)
	}

	currentOperation, err := parameter.NewOperation(parameter.Main, env)
	if err != nil {
		err = failure.Wrap("azami.parameter.current.operation.create", err)
		errlog.Resource(envCtx, nil, "current_operation_create", failure.InvalidError, err)
		return 1
	}

	databaseUrl, err := currentOperation.FetchParameter(ssmClient, envCtx, parameter.ParamFetch{
		Name:       currentOperation.FormatParameter("DATABASE_URL"),
		Decryption: true,
	})
	if err != nil {
		err = failure.Wrap("azami.parameter.database.url.fetch", err)
		errlog.Internal(envCtx, nil, "database_url_fetch", failure.InternalGeneralError, err)
		return 1
	}
	redisAddr, err := currentOperation.FetchParameter(ssmClient, envCtx, parameter.ParamFetch{
		Name:       currentOperation.FormatParameter("REDIS_ADDR"),
		Decryption: false,
	})
	if err != nil {
		err = failure.Wrap("azami.parameter.redis.address.fetch", err)
		errlog.Internal(envCtx, nil, "redis_address_fetch", failure.InternalGeneralError, err)
		return 1
	}
	redisPassword, err := currentOperation.FetchParameter(ssmClient, envCtx, parameter.ParamFetch{
		Name:       currentOperation.FormatParameter("REDIS_PASSWORD"),
		Decryption: true,
	})
	if err != nil {
		err = failure.Wrap("azami.parameter.redis.password.fetch", err)
		errlog.Internal(envCtx, nil, "redis_password_fetch", failure.InternalGeneralError, err)
		return 1
	}
	kafkaAddr, err := currentOperation.FetchParameter(ssmClient, envCtx, parameter.ParamFetch{
		Name:       currentOperation.FormatParameter("KAFKA_ADDR"),
		Decryption: false,
	})
	if err != nil {
		err = failure.Wrap("azami.parameter.kafka.address.fetch", err)
		errlog.Internal(envCtx, nil, "kafka_address_fetch", failure.InternalGeneralError, err)
		return 1
	}

	clientCtx, clientSpan := tracer.Start(rootCtx, "main.client.create")
	defer clientSpan.End()

	kafkaClient, err := kgo.NewClient(
		kgo.DisableAutoCommit(),
		kgo.SeedBrokers(kafkaAddr),
	)
	if err != nil {
		err = failure.Wrap("azami.kafka.client.create", err)
		errlog.Kafka(clientCtx, nil, "client_create", err)
		return 1
	}

	redisClient := redis.NewClient(&redis.Options{
		Addr:     redisAddr,
		Password: redisPassword,
	})

	poolCtx, poolSpan := tracer.Start(rootCtx, "main.pool.connection.create")
	defer poolSpan.End()

	poolConf, err := pgxpool.ParseConfig(databaseUrl)
	if err != nil {
		err = failure.Wrap("azami.database.pool.config.parse", err)
		errlog.Database(poolCtx, nil, "pool_config_parse", err)
		return 1
	}

	pool, err := pgxpool.NewWithConfig(poolCtx, poolConf)
	if err != nil {
		err = failure.Wrap("azami.database.pool.connection.create", err)
		errlog.Database(poolCtx, nil, "pool_connection_create", err)
		return 1
	}

	queries := db.New(pool)

	azami := httpa.New(queries)
	consumer := consumer.New(kafkaClient)
	decision := decision.New(queries, redisClient)

	go func() {
		for {
			err := consumer.CasesClosedPoll()
			if err != nil {
				log.Info(fmt.Sprintf("worker encountered error: %v", err))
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
