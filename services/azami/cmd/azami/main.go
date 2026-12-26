package main

import (
	"azami/app"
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
	"tsubaki/domain"

	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/ssm"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
	"github.com/twmb/franz-go/pkg/kgo"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	shutdownLogger, err := observability.NewLogger(ctx, "azami")
	if err != nil {
		panic(fmt.Errorf("failed to initialize logger: %w", err))
	}
	defer shutdownLogger()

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
	kafkaIAMARN, err := currentOperation.FetchParameter(ssmClient, ctx, parameter.ParamFetch{
		Name:       currentOperation.FormatParameter("KAFKA_IAM_ARN"),
		Decryption: true,
	})
	if err != nil {
		err = failure.Wrap("azami.parameter.kafka.iam.arn.fetch", err)
		panic(fmt.Errorf("failed to fetch KAFKA_IAM_ARN from SSM: %w", err))
	}

	kfk := client.NewKafkaClient(kafkaAddr, kafkaIAMARN)

	kafkaClient, err := kfk.NewKafkaClient(ctx,
		kgo.DisableAutoCommit(),
		kgo.ConsumerGroup("azami"),
		kgo.ConsumeTopics("cases.closed"),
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
	defer pool.Close()
	defer func() { _ = redisClient.Close() }()
	defer kafkaClient.Close()

	a := app.NewAzami(&app.SubDependencies{
		SecretKey: domain.RerollNew(&domain.Reroll{}),
	}, &pkg.Options{
		Pool:  pool,
		Kafka: kafkaClient,
		Redis: redisClient,
	})

	a.Run(ctx)
}
