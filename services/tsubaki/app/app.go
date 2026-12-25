package app

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"pkg"
	"pkg/failure"
	"pkg/intercept"
	"pkg/observability"
	"time"
	"tsubaki/domain"
	db "tsubaki/internal/db/sqlc"
	pb "tsubaki/internal/gen/miko/v1"
	tsubakigrpc "tsubaki/internal/grpc"
	casesclosed "tsubaki/internal/jobs/cases_closed"
	casesopened "tsubaki/internal/jobs/cases_opened"
	"tsubaki/internal/jobs/currency"
	"tsubaki/internal/jobs/reroll"

	"github.com/aws/aws-sdk-go-v2/service/ssm"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/riverdriver/riverpgxv5"
	"golang.org/x/sync/errgroup"
	"google.golang.org/grpc"
)

type SubDependencies struct {
	Currency         intercept.Storer[domain.Currency]
	HttpClient       intercept.HttpDo
	Reroll           intercept.StoreLoader[domain.Reroll]
	CurrentOperation intercept.CurrentOperation
	SsmClient        *ssm.Client
	GrpcAddr         string
	SecretKey        string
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

func (t *Tsubaki) Run(ctx context.Context) {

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
				return casesopened.CasesOpenedOutboxArgs{}, nil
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

	reg := observability.NewMetricsRegistry()
	workers := river.NewWorkers()
	keyRerollWorker := &reroll.KeyRerollWorker{
		Metrics:          observability.NewMetricsDeclaration(false, "tsubaki_key_reroll").NewMetrics(reg),
		Secret:           t.sub.Reroll,
		SSMClient:        t.sub.SsmClient,
		CurrentOperation: t.sub.CurrentOperation,
	}
	casesOpenedOutboxWorker := &casesopened.CasesOpenedOutboxWorker{
		Metrics: observability.NewMetricsDeclaration(false, "tsubaki_cases_opened_outbox").NewMetrics(reg),
		Queries: queries,
		Kafka:   t.p.Kafka,
	}
	currencyWorker := &currency.CurrencyTrackWorker{
		Metrics:    observability.NewMetricsDeclaration(false, "tsubaki_currency_track").NewMetrics(reg),
		HttpClient: t.sub.HttpClient,
		Rates:      t.sub.Currency,
	}
	casesClosedWorker := &casesclosed.CasesClosedWorker{
		Metrics: observability.NewMetricsDeclaration(false, "tsubaki_cases_closed").NewMetrics(reg),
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

	err = riverClient.Start(ctx)
	if err != nil {
		if ctx.Err() != nil {
			return
		}
		err = failure.Wrap("tsubaki.river.client.start", err)
		panic(fmt.Errorf("failed to start River client: %w", err))
	}

	g, errCtx := errgroup.WithContext(ctx)
	g.SetLimit(3)
	defer func() {
		stopCtx, stopCancel := context.WithTimeout(context.WithoutCancel(errCtx), 10*time.Second)
		defer stopCancel()
		if err := riverClient.Stop(stopCtx); err != nil {
			err = failure.Wrap("tsubaki.river.client.stop", err)
			panic(fmt.Errorf("failed to stop River client: %w", err))
		}
	}()

	// FIND REFERENCE AT: https://grpc.io/docs/languages/go/basics/#starting-the-server
	lis, err := net.Listen("tcp", t.sub.GrpcAddr)
	if err != nil {
		err = failure.Wrap("tsubaki.grpc.listener.create", err)
		panic(fmt.Errorf("failed to create gRPC listener: %w", err))
	}

	handler := tsubakigrpc.New(queries, t.sub.SecretKey)
	handler.Metrics = observability.NewMetricsDeclaration(true, "tsubaki_risk_context").NewMetrics(reg)
	grpcServer := grpc.NewServer()
	pb.RegisterRiskContextServiceServer(grpcServer, handler)

	metricsMux := http.NewServeMux()
	metricsMux.Handle("/metrics", promhttp.HandlerFor(reg, promhttp.HandlerOpts{}))
	metricsServer := http.Server{Addr: ":2113", Handler: metricsMux, ReadHeaderTimeout: 3 * time.Second}

	g.Go(func() error {
		if err := metricsServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			return fmt.Errorf("tsubaki.prometheus.server.serve: %w", err)
		}
		return nil
	})

	g.Go(func() error {
		if err := grpcServer.Serve(lis); err != nil && !errors.Is(err, grpc.ErrServerStopped) {
			return fmt.Errorf("tsubaki.grpc.server.serve: %w", err)
		}
		return nil
	})

	g.Go(func() error {
		<-errCtx.Done()
		err := metricsServer.Close()
		grpcServer.GracefulStop()
		return err
	})

	if err := g.Wait(); err != nil {
		panic(err)
	}
}
