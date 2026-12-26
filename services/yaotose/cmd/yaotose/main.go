package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"pkg"
	"pkg/client"
	"pkg/failure"
	"pkg/observability"
	"pkg/parameter"
	"syscall"
	"time"
	tsdomain "tsubaki/domain"
	"yaotose/app"

	ssmconf "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/ssm"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	shutdownLogger, err := observability.NewLogger(ctx, "yaotose")
	if err != nil {
		panic(fmt.Errorf("failed to initialize logger: %w", err))
	}
	defer shutdownLogger()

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

	kafkaIAMARN, err := currentOperation.FetchParameter(ssmClient, ctx, parameter.ParamFetch{
		Name:       currentOperation.FormatParameter("KAFKA_IAM_ARN"),
		Decryption: true,
	})
	if err != nil {
		err = failure.Wrap("yaotose.parameter.kafka.iam.arn.fetch", err)
		panic(fmt.Errorf("failed to fetch KAFKA_IAM_ARN from SSM: %w", err))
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

	defer func() { _ = redisClient.Close() }()

	kfk := client.NewKafkaClient(kafkaAddr, kafkaIAMARN)

	kafkaClient, err := kfk.NewKafkaClient(ctx)
	if err != nil {
		err = failure.Wrap("yaotose.kafka.client.create", err)
		panic(fmt.Errorf("failed to create Kafka client: %w", err))
	}

	defer kafkaClient.Close()

	y := app.NewYaotose(&pkg.Options{
		Pool:  pool,
		Redis: redisClient,
		Kafka: kafkaClient,
	}, &app.SubDependencies{
		SecretKey:  &tsdomain.RerollStore{},
		Currency:   &tsdomain.CurrencyStore{},
		KafkaSync:  kafkaClient,
		EnginePath: "yaotose",
	})

	y.Run(ctx)
}
