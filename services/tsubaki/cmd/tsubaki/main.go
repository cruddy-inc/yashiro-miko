package main

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"pkg"
	"pkg/failure"
	"pkg/observability"
	"pkg/parameter"
	"syscall"
	"time"
	"tsubaki/app"
	"tsubaki/domain"

	ssmconf "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/ssm"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river/riverdriver/riverpgxv5"
	"github.com/riverqueue/river/rivermigrate"
	"github.com/twmb/franz-go/pkg/kgo"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	shutdownLogger, err := observability.NewLogger(ctx, "tsubaki")
	if err != nil {
		panic(fmt.Errorf("failed to initialize logger: %w", err))
	}
	defer shutdownLogger()

	httpClient := http.Client{
		Timeout: 30 * time.Second,
		Transport: &http.Transport{
			Proxy:                 http.ProxyFromEnvironment,
			DialContext:           (&net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
			ForceAttemptHTTP2:     true,
			MaxIdleConns:          100,
			MaxIdleConnsPerHost:   20,
			IdleConnTimeout:       90 * time.Second,
			TLSHandshakeTimeout:   10 * time.Second,
			ExpectContinueTimeout: 1 * time.Second,
		},
	}

	c, err := ssmconf.LoadDefaultConfig(ctx)
	if err != nil {
		err = failure.Wrap("tsubaki.aws.config.load", err)
		panic(fmt.Errorf("failed to load AWS SDK config: %w", err))
	}

	ssmClient := ssm.NewFromConfig(c)

	environment := os.Getenv("ENVIRONMENT")
	if environment == "" {
		err := failure.EmptyValue("ENVIRONMENT")
		err = failure.Wrap("tsubaki.config.environment.variable.fetch", err)
		panic(fmt.Errorf("failed to read required ENVIRONMENT variable: %w", err))
	}

	currentOperation, err := parameter.NewOperation(parameter.Tsubaki, parameter.Env(environment))
	if err != nil {
		err = failure.Wrap("tsubaki.parameter.operation.create", err)
		panic(fmt.Errorf("failed to create SSM parameter operation: %w", err))
	}

	databaseURL, err := currentOperation.FetchParameter(ssmClient, ctx, parameter.ParamFetch{
		Name:       currentOperation.FormatParameter("DATABASE_URL"),
		Decryption: true,
	})
	if err != nil {
		err = failure.Wrap("tsubaki.parameter.database.url.fetch", err)
		panic(fmt.Errorf("failed to fetch DATABASE_URL from SSM: %w", err))
	}

	kafkaAddr, err := currentOperation.FetchParameter(ssmClient, ctx, parameter.ParamFetch{
		Name:       currentOperation.FormatParameter("KAFKA_ADDR"),
		Decryption: false,
	})
	if err != nil {
		err = failure.Wrap("tsubaki.parameter.kafka.address.fetch", err)
		panic(fmt.Errorf("failed to fetch KAFKA_ADDR from SSM: %w", err))
	}

	gRPCAddr, err := currentOperation.FetchParameter(ssmClient, ctx, parameter.ParamFetch{
		Name:       currentOperation.FormatParameter("GRPC_ADDR"),
		Decryption: false,
	})
	if err != nil {
		err = failure.Wrap("tsubaki.parameter.grpc.address.fetch", err)
		panic(fmt.Errorf("failed to fetch GRPC_ADDR from SSM: %w", err))
	}

	secretKey, err := currentOperation.FetchParameter(ssmClient, ctx, parameter.ParamFetch{
		Name:       currentOperation.FormatParameter("SECRET_KEY"),
		Decryption: true,
	})
	if err != nil {
		err = failure.Wrap("tsubaki.parameter.secret.key.fetch", err)
		panic(fmt.Errorf("failed to fetch SECRET_KEY from SSM: %w", err))
	}

	conf, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		err = failure.Wrap("tsubaki.database.pool.config.parse", err)
		panic(fmt.Errorf("failed to parse database pool config: %w", err))
	}

	pool, err := pgxpool.NewWithConfig(ctx, conf)
	if err != nil {
		err = failure.Wrap("tsubaki.database.pool.connection.create", err)
		panic(fmt.Errorf("failed to create database connection pool: %w", err))
	}
	defer pool.Close()

	kafkaClient, err := kgo.NewClient(
		kgo.SeedBrokers(kafkaAddr),
	)
	if err != nil {
		err = failure.Wrap("tsubaki.kafka.client.create", err)
		panic(fmt.Errorf("failed to create Kafka client: %w", err))
	}
	defer kafkaClient.Close()

	migrator, err := rivermigrate.New(riverpgxv5.New(pool), nil)
	if err != nil {
		err = failure.Wrap("tsubaki.river.migrator.create", err)
		panic(fmt.Errorf("failed to create River migrator: %w", err))
	}

	_, err = migrator.Migrate(context.Background(), rivermigrate.DirectionUp, nil)
	if err != nil {
		err = failure.Wrap("tsubaki.river.migrator.migrate", err)
		panic(fmt.Errorf("failed to run River migrations: %w", err))
	}

	t := app.NewTsubaki(&pkg.Options{
		Pool:  pool,
		Kafka: kafkaClient,
	}, &app.SubDependencies{
		Currency:         &domain.CurrencyStore{},
		HttpClient:       &httpClient,
		Reroll:           &domain.RerollStore{},
		CurrentOperation: currentOperation,
		SsmClient:        ssmClient,
		GrpcAddr:         gRPCAddr,
		SecretKey:        secretKey,
	})

	t.Run(ctx)
}
