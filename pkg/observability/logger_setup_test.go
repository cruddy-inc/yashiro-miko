package observability

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
)

// DONE WITH THE HELP OF AI:
func TestNewLoggerFlushesOnShutdown(t *testing.T) {
	previous := slog.Default()
	defer slog.SetDefault(previous)
	received := make(chan []byte, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Error(err)
		}
		received <- body
		w.Header().Set("Content-Type", "application/x-protobuf")
	}))
	defer server.Close()
	t.Setenv("OTEL_EXPORTER_OTLP_LOGS_ENDPOINT", server.URL+"/v1/logs")
	t.Setenv("OTEL_EXPORTER_OTLP_LOGS_COMPRESSION", "none")
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	shutdown, err := NewLogger(ctx, "test-service")
	if err != nil {
		t.Fatal(err)
	}
	slog.With("op", "test-operation").Info("test-message")
	cancel()
	shutdown()
	select {
	case body := <-received:
		for _, value := range []string{"test-service", "test-operation", "test-message"} {
			if !bytes.Contains(body, []byte(value)) {
				t.Errorf("missing %q in OTLP export", value)
			}
		}
	default:
		t.Fatal("no logs exported before shutdown returned")
	}
}
