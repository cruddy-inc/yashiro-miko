package casesclosed

import (
	"context"
	"log/slog"
	"pkg/errlog"
	"pkg/failure"
	"pkg/observability"
	db "tsubaki/internal/db/sqlc"

	"github.com/riverqueue/river"
	"go.opentelemetry.io/otel"
)

type CasesClosedWorker struct {
	river.WorkerDefaults[CasesClosedArgs]
	Metrics *observability.Metrics
	Queries *db.Queries
}

func (c *CasesClosedWorker) Work(ctx context.Context, job *river.Job[CasesClosedArgs]) error {
	return c.Metrics.Run(ctx, c.work)
}

func (c *CasesClosedWorker) work(ctx context.Context) (bool, error) {
	log := slog.With(slog.String("op", "cases_closed_worker"))
	ctx = observability.SetLogger(ctx, log)

	tracer := otel.Tracer("tsubaki/internal/jobs/cases_closed")

	rootCtx, rootSpan := tracer.Start(ctx, "cases.closed.worker.start")
	defer rootSpan.End()

	fetchCtx, fetchSpan := tracer.Start(rootCtx, "cases.closed.expired.fetch")
	defer fetchSpan.End()

	err := c.Queries.DeleteExpiredCasesClosed(fetchCtx)
	if err != nil {
		err = failure.Wrap("tsubaki.cases.closed.expired.delete", err)
		return errlog.Internal(fetchCtx, nil, "expired_delete", failure.InternalGeneralError, err), err
	}

	return false, nil
}
