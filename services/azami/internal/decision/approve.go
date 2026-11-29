package decision

import (
	db "azami/internal/db/sqlc"
	"azami/internal/domain"
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"pkg/errlog"
	"pkg/failure"
	"pkg/logger"
	"time"

	"github.com/bytedance/sonic"
	"go.opentelemetry.io/otel"
)

func (d *Decision) Approve(w http.ResponseWriter, req *http.Request) {
	var decision domain.Decision
	ctx := context.Background()
	log := slog.With(slog.String("op", "cases_closed_aprove"))
	ctx = logger.SetLogger(ctx, log)

	pipe := d.Redis.TxPipeline()

	tracer := otel.Tracer("cases_closed_approve")
	rootCtx, rootSpan := tracer.Start(ctx, "azami.cases.closed.approve.start")
	defer rootSpan.End()

	requestCtx, requestSpan := tracer.Start(rootCtx, "azami.cases.closed.approve.request")
	defer requestSpan.End()

	if err := sonic.ConfigDefault.NewDecoder(req.Body).Decode(&decision); err != nil {
		err = failure.Wrap("azami.json.cases.closed.request.decode", err)
		errlog.Json(requestCtx, w, "cases_closed_request_decode", err)
		return
	}

	databaseCtx, databaseSpan := tracer.Start(rootCtx, "azami.cases.closed.approve.database.insert")
	defer databaseSpan.End()

	item, err := d.Queries.GetFinalizedCasesClosed(databaseCtx, decision.CaseID)
	if err != nil {
		err = failure.Wrap("azami.database.finalized.cases.closed.fetch", err)
		errlog.Database(databaseCtx, w, "finalize_cases_closed_fetch", err)
		return
	}

	var amount int64 = 0
	if item.Amount != nil {
		amount = *item.Amount
	}

	redisCtx, redisSpan := tracer.Start(rootCtx, "azami.cases.closed.approve.redis.insert")
	defer redisSpan.End()

	key := fmt.Sprintf("yaotose:%s:%s:%s:last20", item.TenantID, item.PayerIbanHash, item.PayeeIbanHash)

	pipe.LPush(redisCtx, key, fmt.Sprintf("%d:%s", time.Now().Unix(), amount))
	pipe.LTrim(redisCtx, key, 0, 19)
	pipe.Expire(redisCtx, key, 24*time.Hour)

	_, err = pipe.Exec(redisCtx)
	if err != nil {
		err = failure.Wrap("azami.redis.finalized.cases.closed.lpipeline", err)
		errlog.Redis(redisCtx, nil, "finalized_cases_closed_lpipeline", err)
		return
	}

	err = d.Queries.InsertPayerPayee(databaseCtx, db.InsertPayerPayeeParams{
		TenantID:  item.TenantID,
		PayerHash: item.PayerIbanHash,
		PayeeHash: item.PayeeIbanHash,
		Amount:    amount,
	})
	if err != nil {
		err = failure.Wrap("azami.database.finalized.cases.closed.payer.payee.insert", err)
		errlog.Database(databaseCtx, w, "finalized_cases_closed_payer_payee_insert", err)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = sonic.ConfigDefault.NewEncoder(w).Encode(map[string]string{
		"case_id": decision.CaseID,
		"status":  "APPROVED",
	})
	return
}
