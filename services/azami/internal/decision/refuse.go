package decision

import (
	db "azami/internal/db/sqlc"
	"azami/internal/domain"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"pkg/errlog"
	"pkg/failure"
	"pkg/logger"
	"time"

	"github.com/bytedance/sonic"
	"go.opentelemetry.io/otel"
)

func (d *Decision) Refuse(w http.ResponseWriter, req *http.Request) {
	var decision domain.Decision
	ctx := context.Background()
	log := slog.With(slog.String("op", "cases_closed_refuse"))
	ctx = logger.SetLogger(ctx, log)

	tracer := otel.Tracer("cases_closed_refuse")
	rootCtx, rootSpan := tracer.Start(ctx, "azami.cases.closed.refuse.start")
	defer rootSpan.End()

	requestCtx, requestSpan := tracer.Start(rootCtx, "azami.cases.closed.refuse.request")
	defer requestSpan.End()

	if err := sonic.ConfigDefault.NewDecoder(req.Body).Decode(&decision); err != nil {
		err = failure.Wrap("azami.json.cases.closed.request.decode", err)
		errlog.Json(requestCtx, w, "cases_closed_request_decode", err)
		return
	}

	databaseCtx, databaseSpan := tracer.Start(rootCtx, "azami.cases.closed.refuse.database.insert")
	defer databaseSpan.End()

	item, err := d.Queries.GetFinalizedCasesClosed(databaseCtx, decision.CaseID)
	if err != nil {
		err = failure.Wrap("azami.database.finalized.cases.closed.fetch", err)
		errlog.Database(databaseCtx, w, "finalize_cases_closed_fetch", err)
		return
	}

	var data map[string]any
	_ = json.Unmarshal(item.Payload, &data)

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
		err = failure.Wrap("azami.database.finalized.cases.closed.blacklist.insert", err)
		errlog.Database(databaseCtx, w, "finalized_cases_closed_database_blacklist_insert", err)
		return
	}

	redisCtx, redisSpan := tracer.Start(rootCtx, "azami.cases.closed.refuse.redis.insert")
	defer redisSpan.End()

	_, err = d.Redis.Set(redisCtx, "yaotose:payee:blacklist:"+item.PayeeIbanHash, 1, 24*time.Hour).Result()
	if err != nil {
		err = failure.Wrap("azami.redis.finalized.cases.closed.blacklist.insert", err)
		errlog.Database(redisCtx, w, "finalized_cases_closed_redis_blacklist_insert", err)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = sonic.ConfigDefault.NewEncoder(w).Encode(map[string]string{
		"case_id": decision.CaseID,
		"status":  "REFUSED",
	})
}
