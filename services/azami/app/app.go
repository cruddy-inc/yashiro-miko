package app

import (
	"azami/internal/consumer"
	db "azami/internal/db/sqlc"
	"azami/internal/decision"
	"azami/internal/httpa"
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

	"github.com/go-chi/chi/middleware"
	"github.com/go-chi/chi/v5"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"golang.org/x/sync/errgroup"
)

type SubDependencies struct {
	SecretKey intercept.Loader[domain.Reroll]
}

type Azami struct {
	sub *SubDependencies
	p   *pkg.Options
}

func NewAzami(sub *SubDependencies, p *pkg.Options) *Azami {
	return &Azami{
		sub: sub,
		p:   p,
	}
}

func (a *Azami) Run(ctx context.Context) {
	queries := db.New(a.p.Pool)

	azami := httpa.New(queries)
	consumer := consumer.New(a.p.Kafka, queries)
	decision := decision.New(a.p.Pool, a.p.Redis, a.sub.SecretKey)

	g, errCtx := errgroup.WithContext(ctx)
	g.SetLimit(4)

	reg := observability.NewMetricsRegistry()
	pollMetrics := observability.NewMetricsDeclaration(false, "azami_cases_closed_poll").NewMetrics(reg)
	wrap := httphelper.NewHandler(reg)
	r := chi.NewRouter()

	r.Use(middleware.Recoverer)
	r.Group(func(r chi.Router) {
		r.Route("/azami", func(r chi.Router) {
			r.Post("/poll", wrap.WrapHttp("azami_poll", azami.CasesClosedHandler))
			r.Post("/approve", wrap.WrapHttp("azami_approve", decision.Approve))
			r.Post("/refuse", wrap.WrapHttp("azami_refuse", decision.Refuse))
		})
	})

	g.Go(func() error {
		for {
			err := pollMetrics.Run(errCtx, consumer.CasesClosedPoll)
			if errCtx.Err() != nil {
				return nil
			}
			if err == nil {
				continue
			}
			_, _ = fmt.Fprintf(os.Stderr, "azami cases-closed consumer failed: %v\n", err)
			tick := time.NewTimer(500 * time.Millisecond)
			select {
			case <-errCtx.Done():
				tick.Stop()
				return nil
			case <-tick.C:
			}
		}
	})

	server := http.Server{Addr: ":8081", Handler: r}

	g.Go(func() error {
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			return failure.Wrap("azami.http.listen.serve", err)
		}
		return nil
	})

	metricsMux := http.NewServeMux()
	metricsMux.Handle("/metrics", promhttp.HandlerFor(reg, promhttp.HandlerOpts{}))
	metricsServer := http.Server{Addr: ":2114", Handler: metricsMux, ReadHeaderTimeout: 3 * time.Second}

	g.Go(func() error {
		if err := metricsServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			return fmt.Errorf("azami.prometheus.server.serve: %w", err)
		}
		return nil
	})

	g.Go(func() error {
		<-errCtx.Done()
		return errors.Join(server.Close(), metricsServer.Close())
	})

	if err := g.Wait(); err != nil {
		panic(err)
	}
}
