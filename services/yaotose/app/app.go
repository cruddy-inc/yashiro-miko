package app

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"pkg"
	"pkg/failure"
	"pkg/intercept"
	"tsubaki/domain"
	db "yaotose/internal/db/sqlc"
	"yaotose/internal/httpy"
	"yaotose/internal/rules"

	"github.com/go-chi/chi/v5"
	"golang.org/x/sync/errgroup"
)

type SubDependencies struct {
	SecretKey  intercept.Loader[domain.Reroll]
	Currency   intercept.Loader[domain.Currency]
	KafkaSync  intercept.KafkaSync
	EnginePath string
}

type Yaotose struct {
	P   *pkg.Options
	Sub *SubDependencies
}

func NewYaotose(p *pkg.Options, sub *SubDependencies) *Yaotose {
	return &Yaotose{
		P:   p,
		Sub: sub,
	}
}

func (y *Yaotose) Close() {
	if y.P.Kafka != nil {
		y.P.Kafka.Close()
	}
	if y.P.Redis != nil {
		_ = y.P.Redis.Close()
	}
	if y.P.Pool != nil {
		y.P.Pool.Close()
	}
}

func (y *Yaotose) Run(ctx context.Context) {
	defer y.Close()

	queries := db.New(y.P.Pool)

	goCelEng, err := rules.NewEngine(y.Sub.EnginePath)
	if err != nil {
		err = failure.Wrap("yaotose.cel.engine.create", err)
		panic(fmt.Errorf("failed to create CEL engine: %w", err))
	}

	ya := httpy.New(y.Sub.SecretKey, y.P.Redis, queries, y.P.Pool, goCelEng, y.Sub.KafkaSync, y.Sub.Currency)

	r := chi.NewRouter()

	r.Group(func(r chi.Router) {
		r.Route("/yaotose", func(r chi.Router) {
			r.Post("/incoming", ya.IncomingTransaction)
			r.Get("/health", func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(http.StatusOK)
			})
		})
	})

	server := http.Server{Addr: ":8080", Handler: r}

	g, errCtx := errgroup.WithContext(ctx)
	g.SetLimit(1)

	g.Go(func() error {
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			return failure.Wrap("yaotose.http.listen.serve: %v", err)
		}
		return nil
	})

	<-errCtx.Done()

	err = server.Close()
	if err != nil {
		err = failure.Wrap("yaotose.http.server.close", err)
		panic(fmt.Errorf("failed to close server: %w", err))
	}
}
