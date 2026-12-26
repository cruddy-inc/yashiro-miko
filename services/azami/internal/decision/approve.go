package decision

import (
	db "azami/internal/db/sqlc"
	"azami/internal/domain"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"log/slog"
	"net/http"
	"pkg/crypto"
	"pkg/errlog"
	"pkg/failure"
	azamiv1 "pkg/gen/azami/v1"
	"pkg/observability"
	"time"

	"github.com/bytedance/sonic"
	"github.com/jackc/pgx/v5/pgtype"
	"go.opentelemetry.io/otel"
	"google.golang.org/protobuf/proto"
)

func (d *Decision) Approve(w http.ResponseWriter, req *http.Request) bool {
	var decision domain.Decision
	ctx := req.Context()
	log := slog.With(slog.String("op", "cases_closed_approve"))
	ctx = observability.SetLogger(ctx, log)

	tracer := otel.Tracer("azami/internal/decision")
	rootCtx, rootSpan := tracer.Start(ctx, "cases.closed.approve.start")
	defer rootSpan.End()

	requestCtx, requestSpan := tracer.Start(rootCtx, "cases.closed.request.process")
	defer requestSpan.End()

	if err := sonic.ConfigDefault.NewDecoder(req.Body).Decode(&decision); err != nil {
		err = failure.Wrap("azami.json.cases.closed.request.decode", err)
		return errlog.Json(requestCtx, w, "cases_closed_request_decode", err)
	}

	if req.Header.Get("Content-Type") != "application/json" {
		err := failure.Invalid("header", "'Content-Type' is not 'application/json'")
		err = failure.Wrap("azami.http.cases.closed.header.check", err)
		errlog.Resource(requestCtx, w, "cases_closed_header_check", failure.InvalidError, err)
		return false
	}

	databaseCtx, databaseSpan := tracer.Start(rootCtx, "cases.closed.finalized.fetch")
	defer databaseSpan.End()

	item, err := d.Queries.GetFinalizedCasesClosed(databaseCtx, decision.CaseID)
	if err != nil {
		err = failure.Wrap("azami.database.cases.closed.finalized.fetch", err)
		return errlog.Database(databaseCtx, w, "cases_closed_finalized_fetch", err)
	}

	protoCtx, protoSpan := tracer.Start(rootCtx, "cases.closed.finalized.payload.unmarshal")
	defer protoSpan.End()

	var payload azamiv1.AnalystCaseResponse

	err = proto.Unmarshal(item.Payload, &payload)
	if err != nil {
		err = failure.Wrap("azami.protobuf.cases.closed.finalized.payload.unmarshal", err)
		return errlog.Protobuf(protoCtx, w, "cases_closed_finalized_payload_unmarshal", err)
	}

	if payload.General == nil || payload.Yaotose == nil || payload.Miko == nil || payload.Yaotose.GetScheme() == "" || payload.Yaotose.AmountEuroMinor <= 0 {
		err := failure.Invalid("payload", "missing approval fields or invalid amount")
		err = failure.Wrap("azami.payload.cases.closed.finalized.check", err)
		errlog.Resource(protoCtx, w, "cases_closed_finalized_check", failure.InvalidError, err)
		return false
	}

	t, err := time.Parse(time.DateOnly, payload.Yaotose.DecidedAt)
	if err != nil {
		err = failure.Wrap("azami.time.cases.closed.finalized.parse", err)
		errlog.Resource(protoCtx, w, "cases_closed_finalized_parse", failure.MalformedError, err)
		return false
	}

	normalizeCtx, normalizeSpan := tracer.Start(rootCtx, "approve.iban.normalize")
	defer normalizeSpan.End()

	secret := d.SecretKey.Load()

	payeeCipherBytes, err := base64.StdEncoding.DecodeString(payload.General.PayeeIbanCiphertext)
	if err != nil {
		err = failure.Wrap("azami.approve.payee.iban.cipher.decode", err)
		errlog.Resource(normalizeCtx, w, "payee_iban_cipher_decode", failure.MalformedError, err)
		return false
	}

	payerCipherBytes, err := base64.StdEncoding.DecodeString(payload.General.PayerIbanCiphertext)
	if err != nil {
		err = failure.Wrap("azami.approve.payer.iban.cipher.decode", err)
		errlog.Resource(normalizeCtx, w, "payer_iban_cipher_decode", failure.MalformedError, err)
		return false
	}

	secretKey, err := hex.DecodeString(secret.CurrentSecretKey)
	if err != nil {
		err = failure.Wrap("azami.approve.secret.key.decode", err)
		errlog.Internal(normalizeCtx, w, "secret_key_decode", failure.InternalGeneralError, err)
		return false
	}

	payeeRawIban, err := crypto.Decrypt(string(secretKey), payeeCipherBytes)
	if err != nil {
		err = failure.Wrap("azami.approve.payee.iban.decrypt", err)
		errlog.Resource(normalizeCtx, w, "payee_iban_decrypt", failure.MalformedError, err)
		return false
	}
	payerRawIban, err := crypto.Decrypt(string(secretKey), payerCipherBytes)
	if err != nil {
		err = failure.Wrap("azami.approve.payer.iban.decrypt", err)
		errlog.Resource(normalizeCtx, w, "payer_iban_decrypt", failure.MalformedError, err)
		return false
	}

	amount := payload.Yaotose.AmountEuroMinor
	tx, err := d.Pool.Begin(databaseCtx)
	if err != nil {
		return errlog.Database(databaseCtx, w, "approval_begin", err)
	}
	defer func() { _ = tx.Rollback(databaseCtx) }()
	queries := d.Queries.WithTx(tx)
	err = queries.InsertPayerPayee(databaseCtx, db.InsertPayerPayeeParams{
		TenantID:  item.TenantID,
		PayerHash: item.PayerIbanHash,
		PayeeHash: item.PayeeIbanHash,
		Amount:    amount,
	})
	if err != nil {
		err = failure.Wrap("azami.database.cases.closed.finalized.payer.payee.insert", err)
		return errlog.Database(databaseCtx, w, "cases_closed_finalized_payer_payee_insert", err)
	}

	err = queries.InsertTransaction(databaseCtx, db.InsertTransactionParams{
		BookingDate:      pgtype.Date{Time: t, Valid: true},
		AmountMinor:      amount,
		Currency:         "EUR",
		Scheme:           *payload.Yaotose.Scheme,
		CounterpartyIban: payeeRawIban,
		RemittanceInfo:   payload.Yaotose.GetRemittanceInfo(),
		PayerIban:        payerRawIban,
	})
	if err != nil {
		err = failure.Wrap("azami.database.cases.closed.finalized.transaction.insert", err)
		return errlog.Database(databaseCtx, w, "cases_closed_finalized_transaction_insert", err)
	}

	err = queries.UpdateAccountBalance(databaseCtx, db.UpdateAccountBalanceParams{
		AmountMinor: amount,
		PayerIban:   payerRawIban,
	})
	if err != nil {
		err = failure.Wrap("azami.database.cases.closed.finalized.account.balance.update", err)
		return errlog.Database(databaseCtx, w, "cases_closed_finalized_account_balance_update", err)
	}

	if err := tx.Commit(databaseCtx); err != nil {
		return errlog.Database(databaseCtx, w, "approval_commit", err)
	}
	pipe := d.Redis.TxPipeline()
	redisCtx, redisSpan := tracer.Start(rootCtx, "cases.closed.finalized.lpipeline")
	defer redisSpan.End()

	key := fmt.Sprintf("yaotose:%s:%s:%s:last20", item.TenantID, item.PayerIbanHash, item.PayeeIbanHash)

	pipe.LPush(redisCtx, key, fmt.Sprintf("%d:%d", time.Now().Unix(), amount))
	pipe.LTrim(redisCtx, key, 0, 19)
	pipe.Expire(redisCtx, key, 24*time.Hour)

	_, err = pipe.Exec(redisCtx)
	if err != nil {
		err = failure.Wrap("azami.redis.cases.closed.finalized.lpipeline", err)
		errlog.Redis(redisCtx, nil, "cases_closed_finalized_lpipeline", err)
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = sonic.ConfigDefault.NewEncoder(w).Encode(map[string]string{
		"case_id": decision.CaseID,
		"status":  "APPROVED",
	})
	return false
}
