package httphelper

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"pkg/errlog"
	"pkg/failure"
	"testing"

	"github.com/prometheus/client_golang/prometheus"
)

func TestWrapHttpKeepsRoutesIndependent(t *testing.T) {
	reg := prometheus.NewRegistry()
	wrap := NewHandler(reg)
	mux := http.NewServeMux()
	mux.HandleFunc("/approve", wrap.WrapHttp("approve", func(w http.ResponseWriter, r *http.Request) bool {
		errlog.Resource(r.Context(), w, "header", failure.InvalidError, errors.New("invalid header"))
		return false
	}))
	mux.HandleFunc("/refuse", wrap.WrapHttp("refuse", func(w http.ResponseWriter, r *http.Request) bool {
		return errlog.Internal(r.Context(), w, "save", failure.InternalGeneralError, errors.New("save failed"))
	}))

	for _, tc := range []struct {
		path   string
		status int
	}{
		{"/approve", http.StatusBadRequest},
		{"/refuse", http.StatusInternalServerError},
		{"/approve", http.StatusBadRequest},
	} {
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest(http.MethodPost, tc.path, nil))
		if w.Code != tc.status {
			t.Fatalf("%s returned %d, want %d", tc.path, w.Code, tc.status)
		}
	}

	families, err := reg.Gather()
	if err != nil {
		t.Fatal(err)
	}
	counts := make(map[string]float64)
	for _, family := range families {
		metric := family.Metric[0]
		if metric.Histogram != nil {
			counts[family.GetName()] = float64(metric.Histogram.GetSampleCount())
		} else {
			counts[family.GetName()] = metric.GetCounter().GetValue()
		}
	}
	for name, want := range map[string]float64{
		"approve_requests_total": 2, "approve_duration_seconds": 2, "approve_errors_total": 0,
		"refuse_requests_total": 1, "refuse_duration_seconds": 1, "refuse_errors_total": 1,
	} {
		if got, ok := counts[name]; !ok || got != want {
			t.Errorf("want %s = %v, gathered %v", name, want, counts)
		}
	}
}
