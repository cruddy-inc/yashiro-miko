package httphelper

import (
	"net/http"
	"pkg/observability"
	"time"

	"github.com/prometheus/client_golang/prometheus"
)

type Handler struct {
	reg prometheus.Registerer
}

func NewHandler(reg prometheus.Registerer) *Handler {
	return &Handler{reg: reg}
}

func (h *Handler) WrapHttp(name string, fn func(http.ResponseWriter, *http.Request) bool) http.HandlerFunc {
	metrics := observability.NewMetricsDeclaration(true, name).NewMetrics(h.reg)
	return func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		failed := fn(w, r)
		metrics.Observe(start, failed)
	}
}
