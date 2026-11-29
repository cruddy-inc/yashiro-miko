// Whole utility: The fronted will poll this, to poll the datas and put cleanly to the frontend
package httpa

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"pkg/errlog"
	"pkg/failure"
	"pkg/logger"

	"github.com/bytedance/sonic"
	"go.opentelemetry.io/otel"
)

func (a *Azami) CasesClosedHandler(w http.ResponseWriter, req *http.Request) (*http.Response, error) {
	tracer := otel.Tracer("cases_closed_handler")
	ctx := context.Background()
	log := slog.With(slog.String("op", "cases_closed_handler"))
	ctx = logger.SetLogger(ctx, log)

	rootCtx, rootSpan := tracer.Start(ctx, "azami.cases.closed.handler.start")
	defer rootSpan.End()

	fetchCtx, fetchSpan := tracer.Start(rootCtx, "azami.cases.closed.handler.cases.fetch")
	defer fetchSpan.End()

	records, err := a.Queries.GetUpdatedCasesClosed(fetchCtx)
	if err != nil {
		err = failure.Wrap("azami.database.pending.cases.close.fetch", err)
		errlog.Database(fetchCtx, nil, "pending_cases_closed_fetch", err)
		return nil, err
	}

	for i := 0; i <= len(records); i++ {
		r := records[i]

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		err := sonic.ConfigDefault.NewEncoder(w).Encode(r.Payload)
		if err != nil {
			log.Info(fmt.Sprintf("failed to encode provided payload: %s", r.CaseID))
			continue
		}

		_ = a.Queries.FinalizeCasesClosed(ctx, r.CaseID)
	}

	return nil, nil
}
