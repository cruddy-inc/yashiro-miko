package tsubaki

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"pkg/errlog"
	"pkg/failure"
	"pkg/logger"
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
	"go.opentelemetry.io/otel"
	"google.golang.org/grpc"
)

func main() {
	os.Exit(start())
}

func start() int {
	ctx := context.Background()
	l := logger.NewLogger("tsubaki")
	log := l.With(slog.String("op", "tsubaki.main"))
	ctx = logger.SetLogger(ctx, log)

	tracer := otel.Tracer("tsubaki/cmd/tsubaki")
	rootCtx, rootSpan := tracer.Start(ctx, "main.start")
	defer rootSpan.End()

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

	awsCtx, awsSpan := tracer.Start(rootCtx, "aws.config.load")
	defer awsSpan.End()

	c, err := ssmconf.LoadDefaultConfig(awsCtx)
	if err != nil {
		err = failure.Wrap("tsubaki.aws.config.load", err)
		errlog.Internal(awsCtx, nil, "config_load", failure.InternalGeneralError, err)
		return 1
	}

	ssmClient := ssm.NewFromConfig(c)

	envCtx, envSpan := tracer.Start(rootCtx, "environment.variable.fetch")
	defer envSpan.End()

	environment := os.Getenv("ENVIRONMENT")
	if environment == "" {
		err := failure.EmptyValue("ENVIRONMENT")
		err = failure.Wrap("tsubaki.config.environment.variable.fetch", err)
		fmt.Fprintf(os.Stderr, "tsubaki.main: %v\n", err)
		errlog.Internal(envCtx, nil, "environment_variable_fetch", failure.InternalEmptyValueError, err)
		return 1
	}

	currentOperation, err := parameter.NewOperation(parameter.Tsubaki, parameter.Env(environment))
	if err != nil {
		err = failure.Wrap("tsubaki.parameter.operation.create", err)
		fmt.Fprintf(os.Stderr, "tsubaki.main: %v\n", err)
		errlog.Internal(envCtx, nil, "operation_create", failure.InternalGeneralError, err)
		return 1
	}

	databaseURL, err := currentOperation.FetchParameter(ssmClient, envCtx, parameter.ParamFetch{
		Name:       currentOperation.FormatParameter("DATABASE_URL"),
		Decryption: true,
	})
	if err != nil {
		err = failure.Wrap("tsubaki.parameter.database.url.fetch", err)
		fmt.Fprintf(os.Stderr, "tsubaki.main: %v\n", err)
		errlog.Internal(envCtx, nil, "database_url_fetch", failure.InternalGeneralError, err)
		return 1
	}

	kafkaAddr, err := currentOperation.FetchParameter(ssmClient, envCtx, parameter.ParamFetch{
		Name:       currentOperation.FormatParameter("KAFKA_ADDR"),
		Decryption: false,
	})
	if err != nil {
		err = failure.Wrap("tsubaki.parameter.kafka.address.fetch", err)
		fmt.Fprintf(os.Stderr, "tsubaki.main: %v\n", err)
		errlog.Internal(envCtx, nil, "kafka_address_fetch", failure.InternalGeneralError, err)
		return 1
	}

	gRPCAddr, err := currentOperation.FetchParameter(ssmClient, envCtx, parameter.ParamFetch{
		Name:       currentOperation.FormatParameter("GRPC_ADDR"),
		Decryption: false,
	})
	if err != nil {
		err = failure.Wrap("tsubaki.parameter.grpc.address.fetch", err)
		fmt.Fprintf(os.Stderr, "tsubaki.main: %v\n", err)
		errlog.Internal(envCtx, nil, "grpc_address_fetch", failure.InternalGeneralError, err)
		return 1
	}

	secretKey, err := currentOperation.FetchParameter(ssmClient, envCtx, parameter.ParamFetch{
		Name:       currentOperation.FormatParameter("SECRET_KEY"),
		Decryption: true,
	})
	if err != nil {
		err = failure.Wrap("tsubaki.parameter.secret.key.fetch", err)
		fmt.Fprintf(os.Stderr, "tsubaki.main: %v\n", err)
		errlog.Internal(envCtx, nil, "secret_key_fetch", failure.InternalGeneralError, err)
		return 1
	}

	poolCtx, poolSpan := tracer.Start(rootCtx, "pool.connection.create")
	defer poolSpan.End()

	conf, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		err = failure.Wrap("tsubaki.database.pool.config.parse", err)
		fmt.Fprintf(os.Stderr, "tsubaki.main: %v\n", err)
		errlog.Database(poolCtx, nil, "pool_config_parse", err)
		return 1
	}

	pool, err := pgxpool.NewWithConfig(poolCtx, conf)
	if err != nil {
		err = failure.Wrap("tsubaki.database.pool.connection.create", err)
		fmt.Fprintf(os.Stderr, "tsubaki.main: %v\n", err)
		errlog.Database(poolCtx, nil, "pool_connection_create", err)
		return 1
	}
	defer pool.Close()

	queries := db.New(pool)

	kafkaCtx, kafkaSpan := tracer.Start(rootCtx, "kafka.client.create")
	defer kafkaSpan.End()
	kafkaClient, err := kgo.NewClient(
		kgo.SeedBrokers(kafkaAddr),
	)
	if err != nil {
		err = failure.Wrap("tsubaki.kafka.client.create", err)
		fmt.Fprintf(os.Stderr, "tsubaki.main: %v\n", err)
		errlog.Kafka(kafkaCtx, nil, "client_create", err)
		return 1
	}

	riverCtx, riverSpan := tracer.Start(rootCtx, "river.setup.start")
	defer riverSpan.End()

	riverSetupCtx, riverSetupSpan := tracer.Start(riverCtx, "river.migrator.create")
	defer riverSetupSpan.End()
	migrator, err := rivermigrate.New(riverpgxv5.New(pool), nil)
	if err != nil {
		err = failure.Wrap("tsubaki.river.migrator.create", err)
		fmt.Fprintf(os.Stderr, "tsubaki.main: %v\n", err)
		errlog.Internal(riverSetupCtx, nil, "migrator_create", failure.InternalGeneralError, err)
		return 1
	}

	_, err = migrator.Migrate(context.Background(), rivermigrate.DirectionUp, nil)
	if err != nil {
		err = failure.Wrap("tsubaki.river.migrator.migrate", err)
		fmt.Fprintf(os.Stderr, "tsubaki.main: %v\n", err)
		errlog.Internal(riverSetupCtx, nil, "migrator_migrate", failure.InternalGeneralError, err)
		return 1
	}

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
		Secret:           &domain.RerollStore{},
		SSMClient:        ssmClient,
		CurrentOperation: currentOperation,
	}
	casesOpenedOutboxWorker := &kafka.CasesOpenedOutboxWorker{
		Queries: queries,
		Kafka:   kafkaClient,
	}
	currencyWorker := &currency.CurrencyTrackWorker{
		HttpClient: &httpClient,
		Rates:      &domain.CurrencyStore{},
	}
	casesClosedWorker := &casesclosed.CasesClosedWorker{
		Queries: queries,
	}

	river.AddWorker(workers, keyRerollWorker)
	river.AddWorker(workers, casesOpenedOutboxWorker)
	river.AddWorker(workers, currencyWorker)
	river.AddWorker(workers, casesClosedWorker)

	riverRunCtx, riverRunSpan := tracer.Start(riverCtx, "river.client.start")
	defer riverRunSpan.End()
	riverClient, err := river.NewClient(riverpgxv5.New(pool), &river.Config{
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
		fmt.Fprintf(os.Stderr, "tsubaki.main: %v\n", err)
		errlog.Internal(riverRunCtx, nil, "client_create", failure.InternalGeneralError, err)
		return 1
	}

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	err = riverClient.Start(ctx)
	if err != nil {
		err = failure.Wrap("tsubaki.river.client.start", err)
		fmt.Fprintf(os.Stderr, "main: %v\n", err)
		errlog.Internal(riverRunCtx, nil, "client_start", failure.InternalGeneralError, err)
		return 1
	}
	slog.Info("River started")

	// FIND REFERENCE AT: https://grpc.io/docs/languages/go/basics/#starting-the-server
	connCtx, connSpan := tracer.Start(rootCtx, "grpc.connection.listen")
	defer connSpan.End()
	lis, err := net.Listen("tcp", gRPCAddr)
	if err != nil {
		err = failure.Wrap("tsubaki.grpc.listener.create", err)
		errlog.General(connCtx, nil, "listener_create", failure.InternalGeneralError, err)
		return 1
	}

	handler := tsubakigrpc.New(queries, secretKey)
	grpcServer := grpc.NewServer()
	pb.RegisterRiskContextServiceServer(grpcServer, handler)

	go func() {
		if err := grpcServer.Serve(lis); err != nil {
			errlog.General(rootCtx, nil, "server_serve", failure.InternalGeneralError, err)
		}
	}()

	<-ctx.Done()

	slog.Info("River/gRPC shutting down")
	defer func() {
		err := riverClient.Stop(ctx)
		if err != nil {
			err = failure.Wrap("tsubaki.river.client.stop", err)
			fmt.Fprintf(os.Stderr, "main: %v\n", err)
			errlog.Internal(riverRunCtx, nil, "client_stop", failure.InternalGeneralError, err)
		}
	}()

	return 0
}
