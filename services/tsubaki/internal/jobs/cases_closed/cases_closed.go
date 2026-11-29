package casesclosed

import (
	"context"
	"log/slog"
	"pkg/logger"
	db "tsubaki/internal/db/sqlc"

	"github.com/riverqueue/river"
	"go.opentelemetry.io/otel"
)

type CasesClosedWorker struct {
	river.WorkerDefaults[CasesClosedArgs]
	Queries *db.Queries
}

func (c *CasesClosedWorker) Work(ctx context.Context, job *river.Job[CasesClosedArgs]) error {
	log := slog.With(slog.String("op", "cases_closed_worker"))
	ctx = logger.SetLogger(ctx, log)

	tracer := otel.Tracer("cases_closed_worker")

	rootCtx, rootSpan := tracer.Start(ctx, "tsubaki.cases.closed.worker.start")
	defer rootSpan.End()

	fetchCtx, fetchSpan := tracer.Start(rootCtx, "tsubaki.cases.closed.worker.expired.cases.fetch")
	defer fetchSpan.End()

	_ = c.Queries.DeleteExpiredCasesClosed(fetchCtx)
	return nil
}
