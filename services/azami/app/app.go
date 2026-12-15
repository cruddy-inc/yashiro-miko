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
	"sync"
	"time"

	"github.com/go-chi/chi/middleware"
	"github.com/go-chi/chi/v5"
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

	runCtx, runCancel := context.WithCancel(ctx)
	defer runCancel()

	var wg sync.WaitGroup

	r := chi.NewRouter()

	r.Use(middleware.Recoverer)
	r.Group(func(r chi.Router) {
		r.Route("/azami", func(r chi.Router) {
			r.Post("/poll", azami.CasesClosedHandler)
			r.Post("/approve", decision.Approve)
			r.Post("/refuse", decision.Refuse)
		})
	})

	serverErr := make(chan error, 1)
	wg.Add(2)
	go func() {
		defer wg.Done()
		for {
			if err := consumer.CasesClosedPoll(runCtx); err != nil && runCtx.Err() == nil {
				fmt.Fprintf(os.Stderr, "azami cases-closed consumer failed: %v\n", err)
			}
			tick := time.NewTimer(500 * time.Millisecond)
			select {
			case <-runCtx.Done():
				tick.Stop()
				return
			case <-tick.C:
			}
			continue
		}
	}()

	server := &http.Server{Addr: ":8081", Handler: r}

	go func() {
		defer wg.Done()
		serverErr <- server.ListenAndServe()
	}()

	select {
	case err := <-serverErr:
		runCancel()
		wg.Wait()
		err = failure.Wrap("azami.http.listen.serve", err)
		panic(fmt.Errorf("failed to serve server: %w", err))
	case <-runCtx.Done():
		err := server.Close()
		wg.Wait()
		if err != nil {
			err = failure.Wrap("azami.http.server.close", err)
			panic(fmt.Errorf("failed to close server: %w", err))
		}
		fmt.Fprintln(os.Stdout, "Server successfully closed")
	}
}
