package app

import (
	"context"
	"errors"
	"fmt"
	"net"
	"pkg"
	"pkg/failure"
	"pkg/intercept"
	"sync"
	"time"
	"tsubaki/domain"
	db "tsubaki/internal/db/sqlc"
	pb "tsubaki/internal/gen/miko/v1"
	tsubakigrpc "tsubaki/internal/grpc"
	casesclosed "tsubaki/internal/jobs/cases_closed"
	"tsubaki/internal/jobs/currency"
	"tsubaki/internal/jobs/kafka"
	"tsubaki/internal/jobs/reroll"

	"github.com/aws/aws-sdk-go-v2/service/ssm"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/riverdriver/riverpgxv5"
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
		Secret:           t.sub.Reroll,
		SSMClient:        t.sub.SsmClient,
		CurrentOperation: t.sub.CurrentOperation,
	}
	casesOpenedOutboxWorker := &kafka.CasesOpenedOutboxWorker{
		Queries: queries,
		Kafka:   t.p.Kafka,
	}
	currencyWorker := &currency.CurrencyTrackWorker{
		HttpClient: t.sub.HttpClient,
		Rates:      t.sub.Currency,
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

	err = riverClient.Start(ctx)
	if err != nil {
		if ctx.Err() != nil {
			return
		}
		err = failure.Wrap("tsubaki.river.client.start", err)
		panic(fmt.Errorf("failed to start River client: %w", err))
	}

	var wg sync.WaitGroup

	defer func() {
		stopCtx, stopCancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer stopCancel()
		wg.Wait()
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
	grpcServer := grpc.NewServer()
	pb.RegisterRiskContextServiceServer(grpcServer, handler)

	grpcServerErr := make(chan error, 1)

	wg.Add(1)
	go func() {
		defer wg.Done()
		if err := grpcServer.Serve(lis); err != nil && !errors.Is(err, grpc.ErrServerStopped) {
			grpcServerErr <- err
			return
		}
	}()

	select {
	case <-ctx.Done():
		grpcServer.GracefulStop()
		wg.Wait()
		return
	case err := <-grpcServerErr:
		wg.Wait()
		err = failure.Wrap("tsubaki.grpc.server.serve", err)
		panic(fmt.Errorf("failed to serve gRPC: %w", err))
	}
}
