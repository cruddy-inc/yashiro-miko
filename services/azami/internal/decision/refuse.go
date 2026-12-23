package decision

import (
	db "azami/internal/db/sqlc"
	"azami/internal/domain"
	"context"
	"log/slog"
	"net/http"
	"pkg/errlog"
	"pkg/failure"
	"pkg/observability"
	"time"

	"github.com/bytedance/sonic"
	"go.opentelemetry.io/otel"
)

func (d *Decision) Refuse(w http.ResponseWriter, req *http.Request) bool {
	var decision domain.Decision
	ctx := context.Background()
	log := slog.With(slog.String("op", "cases_closed_refuse"))
	ctx = observability.SetLogger(ctx, log)

	tracer := otel.Tracer("azami/internal/decision")
	rootCtx, rootSpan := tracer.Start(ctx, "cases.closed.refuse.start")
	defer rootSpan.End()

	requestCtx, requestSpan := tracer.Start(rootCtx, "cases.closed.request.decode")
	defer requestSpan.End()

	if err := sonic.ConfigDefault.NewDecoder(req.Body).Decode(&decision); err != nil {
		err = failure.Wrap("azami.json.cases.closed.request.decode", err)
		return errlog.Json(requestCtx, w, "cases_closed_request_decode", err)
	}

	databaseCtx, databaseSpan := tracer.Start(rootCtx, "cases.closed.finalized.fetch")
	defer databaseSpan.End()

	item, err := d.Queries.GetFinalizedCasesClosed(databaseCtx, decision.CaseID)
	if err != nil {
		err = failure.Wrap("azami.database.cases.closed.finalized.fetch", err)
		return errlog.Database(databaseCtx, w, "cases_closed_finalized_fetch", err)
	}

	var data map[string]any
	_ = sonic.Unmarshal(item.Payload, &data)

	var aiMessage *string
	if miko, ok := data["miko"].(map[string]any); ok {
		aiMessage = miko["explanation"].(*string)
	}

	if aiMessage == nil {
		aiMessage = func(s string) *string {
			return &s
		}("UNRECOGNIZED")
	}

	err = d.Queries.InsertBlacklist(databaseCtx, db.InsertBlacklistParams{
		TenantID:  item.TenantID,
		IbanHash:  item.PayeeIbanHash,
		AiMessage: *aiMessage,
	})
	if err != nil {
		err = failure.Wrap("azami.database.cases.closed.finalized.blacklist.insert", err)
		return errlog.Database(databaseCtx, w, "cases_closed_finalized_blacklist_insert", err)
	}

	redisCtx, redisSpan := tracer.Start(rootCtx, "cases.closed.finalized.blacklist.insert")
	defer redisSpan.End()

	_, err = d.Redis.Set(redisCtx, "yaotose:payee:blacklist:"+item.PayeeIbanHash, 1, 24*time.Hour).Result()
	if err != nil {
		err = failure.Wrap("azami.redis.cases.closed.finalized.blacklist.insert", err)
		return errlog.Redis(redisCtx, w, "cases_closed_finalized_blacklist_insert", err)
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = sonic.ConfigDefault.NewEncoder(w).Encode(map[string]string{
		"case_id": decision.CaseID,
		"status":  "REFUSED",
	})
	return false
}
