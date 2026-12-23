// Whole utility: The fronted will poll this, to poll the datas and put cleanly to the frontend
package httpa

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"pkg/errlog"
	"pkg/failure"
	"pkg/observability"

	"go.opentelemetry.io/otel"
)

func (a *Azami) CasesClosedHandler(w http.ResponseWriter, req *http.Request) bool {
	tracer := otel.Tracer("azami/internal/httpa")
	ctx := context.Background()
	log := slog.With(slog.String("op", "cases_closed_handler"))
	ctx = observability.SetLogger(ctx, log)

	rootCtx, rootSpan := tracer.Start(ctx, "cases.closed.handler.start")
	defer rootSpan.End()

	fetchCtx, fetchSpan := tracer.Start(rootCtx, "cases.closed.open.fetch")
	defer fetchSpan.End()

	var failed bool
	records, err := a.Queries.GetUpdatedCasesClosed(fetchCtx)
	if err != nil {
		err = failure.Wrap("azami.database.cases.closed.open.fetch", err)
		failed = errlog.Database(fetchCtx, nil, "cases_closed_open_fetch", err)
	}

	if len(records) == 0 {
		w.WriteHeader(http.StatusNoContent)
		return failed
	}

	for i := 0; i < len(records); i++ {
		r := records[i]

		w.Header().Set("Content-Type", "application/x-protobuf")
		w.WriteHeader(http.StatusOK)
		_, err := w.Write(r.Payload)
		if err != nil {
			failed = true
			log.Info(fmt.Sprintf("failed to write payload to body: %s", r.CaseID))
			continue
		}

		if err := a.Queries.FinalizeCasesClosed(ctx, r.CaseID); err != nil {
			failed = errlog.Database(fetchCtx, nil, "cases_closed_finalize", err) || failed
		}
	}
	return failed
}
