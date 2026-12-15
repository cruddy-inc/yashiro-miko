package app

import (
	"azami/internal/consumer"
	db "azami/internal/db/sqlc"
	"azami/internal/decision"
	"azami/internal/httpa"
	"context"
	"fmt"
	"net/http"
	"os"
	"pkg"
	"pkg/failure"
	"time"

	"github.com/go-chi/chi/middleware"
	"github.com/go-chi/chi/v5"
	"golang.org/x/sync/errgroup"
)

type Azami struct {
	p *pkg.Options
}

func NewAzami(p *pkg.Options) *Azami {
	return &Azami{
		p: p,
	}
}

func (a *Azami) Close() {
	if a.p.Kafka != nil {
		a.p.Kafka.Close()
	}
	if a.p.Redis != nil {
		_ = a.p.Redis.Close()
	}
	if a.p.Pool != nil {
		a.p.Pool.Close()
	}
}

func (a *Azami) Run(ctx context.Context) {
	defer a.Close()

	queries := db.New(a.p.Pool)

	azami := httpa.New(queries)
	consumer := consumer.New(a.p.Kafka, queries)
	decision := decision.New(queries, a.p.Redis)

	g, errCtx := errgroup.WithContext(ctx)
	g.SetLimit(2)

	r := chi.NewRouter()

	r.Use(middleware.Recoverer)
	r.Group(func(r chi.Router) {
		r.Route("/azami", func(r chi.Router) {
			r.Post("/poll", azami.CasesClosedHandler)
			r.Post("/approve", decision.Approve)
			r.Post("/refuse", decision.Refuse)
		})
	})

	g.Go(func() error {
		for {
			if err := consumer.CasesClosedPoll(errCtx); err != nil && errCtx.Err() == nil {
				fmt.Fprintf(os.Stderr, "azami cases-closed consumer failed: %v\n", err)
			}
			tick := time.NewTimer(500 * time.Millisecond)
			select {
			case <-errCtx.Done():
				tick.Stop()
				return nil
			case <-tick.C:
			}
			continue
		}
	})

	server := http.Server{Addr: ":8081", Handler: r}

	g.Go(func() error {
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			return failure.Wrap("azami.http.listen.serve", err)
		}
		return nil
	})
	<-errCtx.Done()
	if err := server.Close(); err != nil {
		err = failure.Wrap("azami.http.server.close", err)
		panic(fmt.Errorf("failed to close azami server: %w", err))
	}

	if err := g.Wait(); err != nil {
		panic(err)
	}
}
