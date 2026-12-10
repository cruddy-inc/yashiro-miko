package app

import (
	"azami/internal/consumer"
	db "azami/internal/db/sqlc"
	"azami/internal/decision"
	"azami/internal/httpa"
	"context"
	"net/http"
	"pkg"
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

func (a *Azami) Run(ctx context.Context) {

	queries := db.New(a.p.Pool)

	azami := httpa.New(queries)
	consumer := consumer.New(a.p.Kafka)
	decision := decision.New(queries, a.p.Redis)

	go func() {
		for {
			err := consumer.CasesClosedPoll()
			if err != nil {
				time.Sleep(1 * time.Second)
				continue
			}
		}
	}()

	r := chi.NewRouter()

	r.Use(middleware.Recoverer)
	r.Group(func(r chi.Router) {
		r.Route("/azami", func(r chi.Router) {
			r.Post("/poll", azami.CasesClosedHandler)
			r.Post("/approve", decision.Approve)
			r.Post("/refuse", decision.Refuse)
		})
	})

	http.ListenAndServe(":8081", r)
}
