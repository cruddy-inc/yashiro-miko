package observability

import (
	"context"
	"fmt"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

type MetricsDeclaration struct {
	Request bool
	Name    string
}

func NewMetricsDeclaration(isRequest bool, name string) *MetricsDeclaration {
	return &MetricsDeclaration{
		Request: isRequest,
		Name:    name,
	}
}

// FIND DOCUMENTATION: https://prometheus.io/docs/guides/go-application/#how-go-exposition-works
func NewMetricsRegistry() *prometheus.Registry {
	reg := prometheus.NewRegistry()
	reg.MustRegister(
		collectors.NewGoCollector(),
		collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}),
	)
	return reg
}

// FIND DOCUMENTATION: https://prometheus.io/docs/guides/go-application/#adding-your-own-metrics
type Metrics struct {
	AppCount      prometheus.Counter
	AppDuration   prometheus.Histogram
	AppErrorCount prometheus.Counter
}

func (md *MetricsDeclaration) NewMetrics(reg prometheus.Registerer) *Metrics {
	f := promauto.With(reg)

	cSuffix := "_executions_total"
	cHelp := fmt.Sprintf("Total number of times %s executed.", md.Name)
	dHelp := fmt.Sprintf("Duration of %s execution in seconds.", md.Name)

	if md.Request {
		cSuffix = "_requests_total"
		cHelp = fmt.Sprintf("Total number of requests sent to %s.", md.Name)
		dHelp = fmt.Sprintf("Duration of %s requests in seconds.", md.Name)
	}

	return &Metrics{
		AppCount: f.NewCounter(prometheus.CounterOpts{
			Name: md.Name + cSuffix,
			Help: cHelp,
		}),
		AppDuration: f.NewHistogram(prometheus.HistogramOpts{
			Name: md.Name + "_duration_seconds",
			Help: dHelp,
		}),
		AppErrorCount: f.NewCounter(prometheus.CounterOpts{
			Name: md.Name + "_errors_total",
			Help: fmt.Sprintf("Total number of errors occurred inside %q.", md.Name),
		}),
	}
}

// Observe records one operation. A rejected request need not be an application failure.
func (m *Metrics) Observe(start time.Time, failed bool) {
	if m == nil {
		return
	}
	m.AppDuration.Observe(time.Since(start).Seconds())
	m.AppCount.Inc()
	if failed {
		m.AppErrorCount.Inc()
	}
}

// Used for simple functions - not for HTTP handlers.
func (m *Metrics) Run(ctx context.Context, fn func(context.Context) (bool, error)) error {
	start := time.Now()
	failed, err := fn(ctx)
	m.Observe(start, failed)
	return err
}
