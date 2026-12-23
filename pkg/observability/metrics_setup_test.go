package observability

import (
	"context"
	"errors"
	"testing"

	"github.com/prometheus/client_golang/prometheus"
	dto "github.com/prometheus/client_model/go"
)

func TestRunSeparatesFailureFromReturnedError(t *testing.T) {
	m := NewMetricsDeclaration(false, "worker").NewMetrics(prometheus.NewRegistry())
	retry := errors.New("retry")
	for _, tc := range []struct {
		failed bool
		err    error
	}{
		{false, retry},
		{true, nil},
		{false, retry},
	} {
		err := m.Run(t.Context(), func(context.Context) (bool, error) {
			return tc.failed, tc.err
		})
		if err != tc.err {
			t.Fatalf("Run returned %v, want %v", err, tc.err)
		}
	}

	for counter, want := range map[prometheus.Counter]float64{m.AppCount: 3, m.AppErrorCount: 1} {
		var metric dto.Metric
		if err := counter.Write(&metric); err != nil {
			t.Fatal(err)
		}
		if got := metric.GetCounter().GetValue(); got != want {
			t.Errorf("%s = %v, want %v", counter.Desc(), got, want)
		}
	}
}
