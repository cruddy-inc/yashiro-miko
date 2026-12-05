package tsubaki

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"pkg"
	"pkg/failure"
	"pkg/parameter"
	"syscall"
	"time"
	"tsubaki/domain"
	db "tsubaki/internal/db/sqlc"
	casesclosed "tsubaki/internal/jobs/cases_closed"
	"tsubaki/internal/jobs/currency"
	"tsubaki/internal/jobs/kafka"
	"tsubaki/internal/jobs/reroll"

	pb "tsubaki/internal/gen/miko/v1"
	tsubakigrpc "tsubaki/internal/grpc"

	ssmconf "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/ssm"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/riverdriver/riverpgxv5"
	"github.com/riverqueue/river/rivermigrate"
	"github.com/twmb/franz-go/pkg/kgo"
	"google.golang.org/grpc"
)

type SubDependencies struct {
	currency         domain.CurrencyStorer
	httpClient       domain.HttpDo
	reroll           domain.RerollStorer
	currentOperation *parameter.CurrentOperation
	ssmClient        *ssm.Client
	grpcAddr         string
	secretKey        string
}

type Tsubaki struct {
	p   *pkg.Options
	sub *SubDependencies
}

func NewTsubaki(p *pkg.Options, sub *SubDependencies) *Tsubaki {
	return &Tsubaki{
		p:   p,
		sub: sub,
	}
}

func main() {
	ctx := context.Background()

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

	t := NewTsubaki(&pkg.Options{
		Pool:  pool,
		Kafka: kafkaClient,
	}, &SubDependencies{
		currency:         &domain.CurrencyStore{},
		httpClient:       &httpClient,
		reroll:           &domain.RerollStore{},
		currentOperation: currentOperation,
		ssmClient:        ssmClient,
		grpcAddr:         gRPCAddr,
		secretKey:        secretKey,
	})

	os.Exit(t.Run(ctx))
}

func (t *Tsubaki) Run(ctx context.Context) int {

	queries := db.New(t.p.Pool)

	periodicJobs := []*river.PeriodicJob{
		river.NewPeriodicJob(
			river.PeriodicInterval(720*time.Hour),
			func() (river.JobArgs, *river.InsertOpts) {
				return reroll.KeyRerollArgs{}, nil
			},
			&river.PeriodicJobOpts{RunOnStart: true},
		),
		river.NewPeriodicJob(
			river.PeriodicInterval(200*time.Millisecond),
			func() (river.JobArgs, *river.InsertOpts) {
				return kafka.CasesOpenedOutboxArgs{}, nil
			},
			&river.PeriodicJobOpts{RunOnStart: true},
		),
		river.NewPeriodicJob(
			river.PeriodicInterval(6*time.Hour),
			func() (river.JobArgs, *river.InsertOpts) {
				return currency.CurrencyTrackArgs{}, nil
			},
			&river.PeriodicJobOpts{RunOnStart: true},
		),
		river.NewPeriodicJob(
			river.PeriodicInterval(6*time.Hour),
			func() (river.JobArgs, *river.InsertOpts) {
				return casesclosed.CasesClosedArgs{}, nil
			},
			&river.PeriodicJobOpts{RunOnStart: true},
		),
	}

	workers := river.NewWorkers()
	keyRerollWorker := &reroll.KeyRerollWorker{
		Secret:           t.sub.reroll,
		SSMClient:        t.sub.ssmClient,
		CurrentOperation: t.sub.currentOperation,
	}
	casesOpenedOutboxWorker := &kafka.CasesOpenedOutboxWorker{
		Queries: queries,
		Kafka:   t.p.Kafka,
	}
	currencyWorker := &currency.CurrencyTrackWorker{
		HttpClient: t.sub.httpClient,
		Rates:      t.sub.currency,
	}
	casesClosedWorker := &casesclosed.CasesClosedWorker{
		Queries: queries,
	}

	river.AddWorker(workers, keyRerollWorker)
	river.AddWorker(workers, casesOpenedOutboxWorker)
	river.AddWorker(workers, currencyWorker)
	river.AddWorker(workers, casesClosedWorker)

	riverClient, err := river.NewClient(riverpgxv5.New(t.p.Pool), &river.Config{
		Workers:     workers,
		MaxAttempts: 3,
		Queues: map[string]river.QueueConfig{
			river.QueueDefault: {
				MaxWorkers: 15,
			},
		},
		PeriodicJobs: periodicJobs,
	})
	if err != nil {
		err = failure.Wrap("tsubaki.river.client.create", err)
		panic(fmt.Errorf("failed to create River client: %w", err))
	}

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	err = riverClient.Start(ctx)
	if err != nil {
		err = failure.Wrap("tsubaki.river.client.start", err)
		panic(fmt.Errorf("failed to start River client: %w", err))
	}

	// FIND REFERENCE AT: https://grpc.io/docs/languages/go/basics/#starting-the-server
	lis, err := net.Listen("tcp", t.sub.grpcAddr)
	if err != nil {
		err = failure.Wrap("tsubaki.grpc.listener.create", err)
		panic(fmt.Errorf("failed to create gRPC listener: %w", err))
	}

	handler := tsubakigrpc.New(queries, t.sub.secretKey)
	grpcServer := grpc.NewServer()
	pb.RegisterRiskContextServiceServer(grpcServer, handler)

	go func() {
		if err := grpcServer.Serve(lis); err != nil {
			err = failure.Wrap("tsubaki.grpc.server.serve", err)
			panic(fmt.Errorf("failed to serve gRPC: %w", err))
		}
	}()

	<-ctx.Done()

	defer func() {
		err := riverClient.Stop(ctx)
		if err != nil {
			err = failure.Wrap("tsubaki.river.client.stop", err)
			panic(fmt.Errorf("failed to stop River client: %w", err))
		}
	}()

	return 0
}
