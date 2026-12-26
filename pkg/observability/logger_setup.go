package observability

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"time"

	"go.opentelemetry.io/contrib/bridges/otelslog"
)

type key struct{}

// NewLogger installs the process-wide slog logger and returns its shutdown function.
func NewLogger(ctx context.Context, serviceName string) (func(), error) {
	provider, err := SetupLogger(ctx, serviceName)
	if err != nil {
		return nil, err
	}
	slog.SetDefault(otelslog.NewLogger(serviceName, otelslog.WithLoggerProvider(provider)))
	return func() {
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := provider.Shutdown(shutdownCtx); err != nil {
			_, _ = fmt.Fprintln(os.Stderr, "failed to shut down logger:", err)
		}
	}, nil
}

func SetLogger(ctx context.Context, log *slog.Logger) context.Context {
	return context.WithValue(ctx, key{}, log)
}

func GetLogger(ctx context.Context) *slog.Logger {
	log, ok := ctx.Value(key{}).(*slog.Logger)
	if ok {
		return log
	}
	return slog.Default()
}
