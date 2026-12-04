package casesclosed

import (
	"context"
	"log/slog"
	"pkg/errlog"
	"pkg/failure"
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

	tracer := otel.Tracer("tsubaki/internal/jobs/cases_closed")

	rootCtx, rootSpan := tracer.Start(ctx, "cases.closed.worker.start")
	defer rootSpan.End()

	fetchCtx, fetchSpan := tracer.Start(rootCtx, "cases.closed.expired.fetch")
	defer fetchSpan.End()

	err := c.Queries.DeleteExpiredCasesClosed(fetchCtx)
	if err != nil {
		err = failure.Wrap("tsubaki.cases.closed.expired.delete", err)
		errlog.Internal(fetchCtx, nil, "expired_delete", failure.InternalGeneralError, err)
		return err
	}

	return nil
}
