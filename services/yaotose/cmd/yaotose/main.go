package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"pkg/errlog"
	"pkg/failure"
	"pkg/logger"
	"pkg/parameter"
	"time"
	"tsubaki/domain"
	db "yaotose/internal/db/sqlc"
	"yaotose/internal/httpy"
	"yaotose/internal/rules"

	ssmconf "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/ssm"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
	"github.com/twmb/franz-go/pkg/kgo"
	"go.opentelemetry.io/otel"
)

func main() {
	os.Exit(start())
}

// start first with postgres, redis, go-cel, kafka in finale
func start() int {
	ctx := context.Background()
	l := logger.NewLogger("yaotose")
	log := l.With(slog.String("op", "yaotose.main"))
	ctx = logger.SetLogger(ctx, log)

	tracer := otel.Tracer("yaotose/cmd/yaotose")

	rootCtx, rootSpan := tracer.Start(ctx, "main.start")
	defer rootSpan.End()

	awsCtx, awsSpan := tracer.Start(rootCtx, "aws.config.load")
	defer awsSpan.End()

	c, err := ssmconf.LoadDefaultConfig(awsCtx)
	if err != nil {
		err = failure.Wrap("yaotose.aws.config.load", err)
		errlog.Internal(awsCtx, nil, "config_load", failure.InternalGeneralError, err)
		return 1
	}

	ssmClient := ssm.NewFromConfig(c)

	envCtx, envSpan := tracer.Start(rootCtx, "environment.variable.fetch")
	defer envSpan.End()

	environment := os.Getenv("ENVIRONMENT")
	if environment == "" {
		err := failure.EmptyValue("ENVIRONMENT")
		err = failure.Wrap("yaotose.config.environment.variable.fetch", err)
		fmt.Fprintf(os.Stderr, "yaotose.main: %v\n", err)
		errlog.Internal(envCtx, nil, "environment_variable_fetch", failure.InternalEmptyValueError, err)
		return 1
	}

	currentOperation, err := parameter.NewOperation(parameter.Yaotose, parameter.Env(environment))
	if err != nil {
		err = failure.Wrap("yaotose.parameter.operation.create", err)
		fmt.Fprintf(os.Stderr, "yaotose.main: %v\n", err)
		errlog.Internal(envCtx, nil, "operation_create", failure.InternalGeneralError, err)
		return 1
	}

	databaseURL, err := currentOperation.FetchParameter(ssmClient, envCtx, parameter.ParamFetch{
		Name:       currentOperation.FormatParameter("DATABASE_URL"),
		Decryption: true,
	})
	if err != nil {
		err = failure.Wrap("yaotose.parameter.database.url.fetch", err)
		fmt.Fprintf(os.Stderr, "yaotose.main: %v\n", err)
		errlog.Internal(envCtx, nil, "database_url_fetch", failure.InternalGeneralError, err)
		return 1
	}

	redisAddr, err := currentOperation.FetchParameter(ssmClient, envCtx, parameter.ParamFetch{
		Name:       currentOperation.FormatParameter("REDIS_ADDR"),
		Decryption: false,
	})
	if err != nil {
		err = failure.Wrap("yaotose.parameter.redis.address.fetch", err)
		fmt.Fprintf(os.Stderr, "yaotose.main: %v\n", err)
		errlog.Internal(envCtx, nil, "redis_address_fetch", failure.InternalGeneralError, err)
		return 1
	}

	redisPass, err := currentOperation.FetchParameter(ssmClient, envCtx, parameter.ParamFetch{
		Name:       currentOperation.FormatParameter("REDIS_PASSWORD"),
		Decryption: true,
	})
	if err != nil {
		err = failure.Wrap("yaotose.parameter.redis.password.fetch", err)
		fmt.Fprintf(os.Stderr, "yaotose.main: %v\n", err)
		errlog.Internal(envCtx, nil, "redis_password_fetch", failure.InternalGeneralError, err)
		return 1
	}

	kafkaAddr, err := currentOperation.FetchParameter(ssmClient, envCtx, parameter.ParamFetch{
		Name:       currentOperation.FormatParameter("KAFKA_ADDR"),
		Decryption: false,
	})
	if err != nil {
		err = failure.Wrap("yaotose.parameter.kafka.address.fetch", err)
		fmt.Fprintf(os.Stderr, "yaotose.main: %v\n", err)
		errlog.Internal(envCtx, nil, "kafka_address_fetch", failure.InternalGeneralError, err)
		return 1
	}

	poolCtx, poolSpan := tracer.Start(rootCtx, "pool.connection.create")
	defer poolSpan.End()
	conf, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		err = failure.Wrap("yaotose.database.pool.config.parse", err)
		fmt.Fprintf(os.Stderr, "yaotose.main: %v\n", err)
		errlog.Database(poolCtx, nil, "pool_config_parse", err)
		return 1
	}

	pool, err := pgxpool.NewWithConfig(poolCtx, conf)
	if err != nil {
		err = failure.Wrap("yaotose.database.pool.connection.create", err)
		fmt.Fprintf(os.Stderr, "yaotose.main: %v\n", err)
		errlog.Database(poolCtx, nil, "pool_connection_create", err)
		return 1
	}
	defer pool.Close()

	queries := db.New(pool)

	decisionCtx, decisionSpan := tracer.Start(rootCtx, "cel.engine.create")
	defer decisionSpan.End()
	goCelEng, err := rules.NewEngine()
	if err != nil {
		err = failure.Wrap("yaotose.cel.engine.create", err)
		fmt.Fprintf(os.Stderr, "yaotose.main: %v\n", err)
		errlog.General(decisionCtx, nil, "engine_create", failure.InternalGeneralError, err)
		return 1
	}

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
		fmt.Fprintf(os.Stderr, "yaotose.main: %v\n", err)
		errlog.Kafka(decisionCtx, nil, "client_create", err)
		return 1
	}

	ya := httpy.New(&domain.RerollStore{}, redisClient, queries, pool, goCelEng, kafkaClient, &domain.CurrencyStore{})

	r := chi.NewRouter()

	r.Group(func(r chi.Router) {
		r.Route("/yaotose", func(r chi.Router) {
			r.Post("/incoming", ya.IncomingTransaction)
		})
	})

	return 0
}
