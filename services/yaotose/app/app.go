package app

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"pkg"
	"pkg/failure"
	httphelper "pkg/http"
	"pkg/intercept"
	"pkg/observability"
	"time"
	"tsubaki/domain"
	db "yaotose/internal/db/sqlc"
	"yaotose/internal/httpy"
	"yaotose/internal/rules"

	"github.com/go-chi/chi/v5"
	"github.com/prometheus/client_golang/prometheus/promhttp"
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

func (y *Yaotose) Run(ctx context.Context) {
	queries := db.New(y.P.Pool)

	goCelEng, err := rules.NewEngine(y.Sub.EnginePath)
	if err != nil {
		err = failure.Wrap("yaotose.cel.engine.create", err)
		panic(fmt.Errorf("failed to create CEL engine: %w", err))
	}

	ya := httpy.New(y.Sub.SecretKey, y.P.Redis, queries, y.P.Pool, goCelEng, y.Sub.KafkaSync, y.Sub.Currency)

	reg := observability.NewMetricsRegistry()

	wrap := httphelper.NewHandler(reg)

	r := chi.NewRouter()

	r.Group(func(r chi.Router) {
		r.Route("/yaotose", func(r chi.Router) {
			r.Get("/health", func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(http.StatusOK)
			})

			r.Group(func(r chi.Router) {
				r.Post("/incoming", wrap.WrapHttp("yaotose_incoming", ya.IncomingTransaction))
			})
		})
	})

	yaotoseServer := http.Server{Addr: ":8080", Handler: r}

	mutxHand := http.NewServeMux()
	mutxHand.Handle("/metrics", promhttp.HandlerFor(reg, promhttp.HandlerOpts{}))

	metricsServer := http.Server{Addr: ":2112", Handler: mutxHand, ReadHeaderTimeout: 3 * time.Second}

	g, errCtx := errgroup.WithContext(ctx)
	g.SetLimit(3)

	g.Go(func() error {
		if err := yaotoseServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			return failure.Wrap("yaotose.http.listen.serve: %v", err)
		}
		return nil
	})

	g.Go(func() error {
		if err := metricsServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			return fmt.Errorf("yaotose.prometheus.server.serve: %w", err)
		}
		return nil
	})

	g.Go(func() error {
		<-errCtx.Done()

		err = yaotoseServer.Close()
		if err != nil {
			err = failure.Wrap("yaotose.http.yaotose.server.close", err)
			return fmt.Errorf("failed to close server: %w", err)
		}
		err = metricsServer.Close()
		if err != nil {
			err = failure.Wrap("yaotose.http.metrics.server.close", err)
			return fmt.Errorf("failed to close server: %w", err)
		}
		return nil
	})

	if err := g.Wait(); err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "yaotose.errgroup.wait.check: %v", err)
	}
}
