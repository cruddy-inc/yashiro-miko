package httpy

import (
	"context"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"log/slog"
	"net/http"
	"pkg/crypto"
	"pkg/errlog"
	"pkg/failure"
	yaotosev1 "pkg/gen/yaotose/v1"
	"pkg/logger"
	"strconv"
	"strings"
	"time"
	db "yaotose/internal/db/sqlc"
	"yaotose/internal/domain"
	"yaotose/internal/normalize"

	"github.com/bytedance/sonic"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"github.com/twmb/franz-go/pkg/kgo"
	"go.opentelemetry.io/otel"
	"google.golang.org/protobuf/proto"
)

func (y *Yaotose) IncomingTransaction(w http.ResponseWriter, r *http.Request) {
	var req domain.IncomingPayment

	tracer := otel.Tracer("yaotose/internal/httpy")
	ctx := context.Background()

	log := slog.With(slog.String("op", "yaotose_incoming_request"))
	ctx = logger.SetLogger(ctx, log)

	rootCtx, rootSpan := tracer.Start(ctx, "transaction.incoming.start")
	defer rootSpan.End()

	err := sonic.ConfigDefault.NewDecoder(r.Body).Decode(&req)
	if err != nil {
		err = failure.Wrap("yaotose.json.request.decode", err)
		errlog.Json(rootCtx, w, "request_decode", err)
		return
	}

	normalizeCtx, normalizeSpan := tracer.Start(rootCtx, "transaction.data.normalize")
	defer normalizeSpan.End()
	payeeNormalized, err := normalize.NormalizeIBAN(req.PayeeIban)
	if err != nil {
		err = failure.Wrap("yaotose.http.payee.iban.normalize", err)
		errlog.Resource(normalizeCtx, w, "payee_iban_normalize", failure.InvalidError, err)
		return
	}

	tx, err := y.Pool.Begin(rootCtx)
	if err != nil {
		err = failure.Wrap("yaotose.database.transaction.begin", err)
		errlog.Database(rootCtx, w, "transaction_begin", err)
		return
	}

	queries := y.Queries.WithTx(tx)
	defer tx.Rollback(rootCtx)

	secretKey := y.SecretKey.Load()
	if secretKey == nil {
		err := failure.InternalGeneral("secret_key_load", "empty secret key structure")
		err = failure.Wrap("yaotose.http.secret.key.load.check", err)
		errlog.Internal(normalizeCtx, w, "secret_key_load_check", failure.InternalEmptyValueError, err)
		return
	}

	currKey, err := hex.DecodeString(secretKey.CurrentSecretKey)
	if err != nil {
		err = failure.Wrap("yaotose.crypto.secret.key.decode", err)
		errlog.Internal(rootCtx, w, "secret_key_decode", failure.InternalGeneralError, err)
		return
	}
	prevKey, err := hex.DecodeString(secretKey.CurrentSecretKey)
	if err != nil {
		err = failure.Wrap("yaotose.crypto.secret.key.decode", err)
		errlog.Internal(rootCtx, w, "secret_key_decode", failure.InternalGeneralError, err)
		return
	}

	currPayeeToken := crypto.HMAC(currKey, payeeNormalized)
	if currPayeeToken == "" {
		err := failure.InternalGeneral("secret_key_hmac", "failed to generate HMAC for payee IBAN")
		err = failure.Wrap("yaotose.http.payee.iban.hmac", err)
		errlog.Internal(normalizeCtx, w, "payee_iban_hmac", failure.InternalEmptyValueError, err)
		return
	}
	prevPayeeToken := crypto.HMAC(prevKey, payeeNormalized)
	if prevPayeeToken == "" {
		err := failure.InternalGeneral("secret_key_hmac", "failed to generate HMAC for previous payee IBAN")
		err = failure.Wrap("yaotose.http.payee.iban.hmac.previous", err)
		errlog.Internal(normalizeCtx, w, "payee_iban_hmac_previous", failure.InternalEmptyValueError, err)
		return
	}

	blacklistCtx, blacklistSpan := tracer.Start(rootCtx, "payee.blacklist.check")
	defer blacklistSpan.End()
	// Fail-Fast
	blacklistTimeout, cancelBlacklist := context.WithTimeout(blacklistCtx, 12*time.Millisecond)
	defer cancelBlacklist()
	_, err = y.Redis.Get(blacklistTimeout, "yaotose:payee:blacklist:"+currPayeeToken).Result()
	if err != nil {
		_, err = y.Redis.Get(blacklistTimeout, "yaotose:payee:blacklist:"+prevPayeeToken).Result()
	}
	switch {
	// payee is not blacklisted
	case err == redis.Nil:
		// Continue workflow
	// payee is blacklisted
	case err == nil:
		err := failure.Forbidden("transaction", "payee is blacklisted")
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusForbidden)
		sonic.ConfigStd.NewEncoder(w).Encode(map[string]error{
			"message": err,
		})
		return
	// Redis might be down, fallback to postgres
	default:
		postgresTimeout, cancelPSLQ := context.WithTimeout(blacklistCtx, 25*time.Millisecond)
		defer cancelPSLQ()
		exists, err := queries.GetBlacklist(postgresTimeout, db.GetBlacklistParams{
			CurrIbanHash: currPayeeToken,
			PrevIbanHash: prevPayeeToken,
			TenantID:     req.TenantID,
		})
		if err != nil {
			err = failure.Wrap("yaotose.database.payee.blacklist.check", err)
			errlog.Database(blacklistCtx, w, "payee_blacklist_check", err)
			return
		}
		if exists {
			err := failure.Forbidden("transaction", "payee is blacklisted")
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusForbidden)
			sonic.ConfigStd.NewEncoder(w).Encode(map[string]error{
				"message": err,
			})
			return
		}
		// Nothing matches, payee is not blacklisted
	}

	payerNormalized, err := normalize.NormalizeIBAN(req.PayerIban)
	if err != nil {
		err = failure.Wrap("yaotose.http.payer.iban.normalize", err)
		errlog.Resource(normalizeCtx, w, "payer_iban_normalize", failure.InvalidError, err)
		return
	}

	if len(payerNormalized) < 15 || len(payeeNormalized) < 15 {
		err := failure.Invalid("iban_length", "invalid iban length")
		err = failure.Wrap("yaotose.http.payee.iban.length.check", err)
		errlog.Resource(normalizeCtx, w, "payee_iban_length_check", failure.InvalidError, err)
		return
	}

	var differentCountries bool
	var sameBank *bool

	if payerNormalized[0:1] != payeeNormalized[0:1] {
		differentCountries = true
		sameBank = nil
	} else {
		payerC := normalize.GetBankIdentifier(payerNormalized)
		payeeC := normalize.GetBankIdentifier(payeeNormalized)
		if payerC != payeeC {
			differentCountries = false
			sameBank = func(b bool) *bool {
				return &b
			}(false)
		} else {
			differentCountries = false
			sameBank = func(b bool) *bool {
				return &b
			}(true)
		}
	}

	payerToken := crypto.HMAC(currKey, payerNormalized)
	if payerToken == "" {
		err := failure.InternalGeneral("secret_key_hmac", "failed to generate HMAC for payer IBAN")
		err = failure.Wrap("yaotose.http.payer.iban.hmac", err)
		errlog.Internal(normalizeCtx, w, "payer_iban_hmac", failure.InternalEmptyValueError, err)
		return
	}

	amountCent := normalize.AmountToCent(req.Amount)
	if amountCent == "" {
		err := failure.Invalid("amount", "invalid character")
		err = failure.Wrap("yaotose.currency.amount.to.cent.convert", err)
		errlog.Resource(normalizeCtx, w, "amount_to_cent_convert", failure.InvalidError, err)
		return
	}

	c := normalize.AmountNew(y.Currency)

	amountEuro, err := c.AmountToEurCent(normalizeCtx, amountCent, normalize.Upper(req.Currency))
	if err != nil {
		err = failure.Wrap("yaotose.currency.amount.euro.convert", err)
		errlog.Resource(normalizeCtx, w, "amount_euro_convert", failure.MalformedError, err)
		return
	}

	key := fmt.Sprintf("yaotose:%s:%s:%s:last20", string(req.TenantID), payerToken, currPayeeToken)

	historyCtx, historySpan := tracer.Start(rootCtx, "transaction.history.fetch")
	defer historySpan.End()
	rulesTimeout, cancelRules := context.WithTimeout(historyCtx, 10*time.Millisecond)
	defer cancelRules()

	// We get a slice of the values
	data := y.Redis.LRange(rulesTimeout, key, 0, 19)

	var transactionsWithin24 int
	var amountWithin24 int64
	var transactionsWithin1 int
	var amountWithin1 int64

	items, err := data.Result()
	if err != nil {
		if err == redis.Nil {
			// No transactions found, continue with zero values
			transactionsWithin24 = 0
			amountWithin24 = 0
			transactionsWithin1 = 0
			amountWithin1 = 0
		} else {
			err = failure.Wrap("yaotose.redis.transaction.history.fetch", err)
			errlog.Redis(historyCtx, w, "transaction_history_fetch", err)
			return
		}
	}

	oneHourThreshold := time.Now().Add(time.Hour).Unix()

	if len(items) > 0 {
		for _, item := range items {
			t, a, found := strings.Cut(item, ":")
			if !found {
				continue
			}
			// time
			ti, err := strconv.ParseInt(t, 10, 64)
			if err != nil {
				continue
			}
			// amount
			am, err := strconv.ParseInt(a, 10, 64)
			if err != nil {
				continue
			}

			if ti <= oneHourThreshold {
				transactionsWithin1++
				amountWithin1 += am
			}

			transactionsWithin24++
			amountWithin24 += am
		}
	}

	var knownPayee bool
	var nPayments *int32
	var maxAmount *int64
	var firstTransaction *int64
	var lastTransaction *int64
	info, err := queries.GetPayerPayee(historyCtx, db.GetPayerPayeeParams{
		TenantID:  req.TenantID,
		PayerHash: payerToken,
		PayeeHash: currPayeeToken,
	})
	if err == nil {
		knownPayee = true
		nPayments = &info.NPayments
		maxAmount = &info.MaxAmount
		firstTransaction = &info.FirstTransaction
		lastTransaction = &info.LastTransaction
	}

	evalCtx, evalSpan := tracer.Start(rootCtx, "decision.evaluate")
	defer evalSpan.End()
	verdict, err := y.Engine.Evaluate(map[string]any{
		"remote_access_detected": req.RemoteAccessDetected,
		"active_phone_call":      req.ActivePhoneCall,
		"known_payee":            knownPayee,
		"amount_eur_minor":       amountEuro,
		"payee_verification":     req.PayeeVerification,
		"n_payments":             nPayments,
		"max_minor":              maxAmount,
		"now":                    time.Now().Unix(),
		"first_transaction":      firstTransaction,
		"last_transaction":       lastTransaction,
		"segment":                req.Segment,
		"count_1h":               transactionsWithin1,
		"sum_1h":                 amountWithin1,
		"count_24h":              transactionsWithin24,
		"sum_24h":                amountWithin24,
	})
	if err != nil {
		err = failure.Wrap("yaotose.cel.rules.evaluate", err)
		errlog.General(evalCtx, w, "rules_evaluate", failure.InternalGeneralError, err)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	s := sonic.ConfigStd.NewEncoder(w)

	if verdict.Decision == "ALLOW" {
		rawBytes, err := sonic.Marshal(r.Body)
		if err != nil {
			err = failure.Wrap("yaotose.json.request.body.marshal", err)
			errlog.Json(evalCtx, w, "request_body_marshal", err)
			return
		}
		_ = s.Encode(rawBytes)
		return
	}

	_ = s.Encode(map[string]string{
		"message": "Transaction has been stopped due to suspiciou activities, please, contact the operator if it's a misunderstanding",
	})

	encryptCtx, encryptSpan := tracer.Start(rootCtx, "iban.encrypt")
	defer encryptSpan.End()
	sT, err := crypto.EncryptVaultIban(currKey, normalize.PadTo32(payerNormalized))
	if err != nil {
		err = failure.Wrap("yaotose.crypto.payer.iban.encrypt", err)
		errlog.Resource(encryptCtx, w, "payer_iban_encrypt", failure.MalformedError, err)
		return
	}
	rT, err := crypto.EncryptVaultIban(currKey, normalize.PadTo32(payeeNormalized))
	if err != nil {
		err = failure.Wrap("yaotose.crypto.payee.iban.encrypt", err)
		errlog.Resource(encryptCtx, w, "payee_iban_encrypt", failure.MalformedError, err)
		return
	}

	payerS := base64.StdEncoding.EncodeToString(sT)
	payeeS := base64.StdEncoding.EncodeToString(rT)

	caseId := uuid.Must(uuid.NewV7()).String()
	caseForm := fmt.Sprintf("case.%s.%s.%s", req.TenantID, payerS, payeeS)
	caseByte := []byte(caseForm)

	var payerToPaye *yaotosev1.PayerToPayeeInteraction
	if knownPayee {
		payerToPaye = &yaotosev1.PayerToPayeeInteraction{
			KnownPayee:                   knownPayee,
			NPayments:                    nPayments,
			MaxAmountSentMinor:           maxAmount,
			TransactionsWithin_1Hour:     int32(transactionsWithin1),
			AmountSentWithin_1HourMinor:  int32(amountWithin1),
			TransactionsWithin_24Hour:    int32(transactionsWithin24),
			AmountSentWithin_24HourMinor: int32(amountWithin24),
			FirstTransactionUnix:         firstTransaction,
			LastTransactionUnix:          lastTransaction,
			SameBank:                     sameBank,
			DifferentCountries:           differentCountries,
		}
	}

	value := yaotosev1.Envelope{
		CaseId:          caseId,
		TenantId:        req.TenantID,
		PayerIbanHash:   payerS,
		PayeeIbanHash:   payeeS,
		YaotoseDecision: verdict.Decision,
		RulesFired: &yaotosev1.YaotoseData{
			Rules:  verdict.SuspicionAlert,
			Weight: int32(verdict.Weight),
		},
		CurrentTransactionInfo: &yaotosev1.CurrentTransactionInfo{
			Segment:              req.Segment,
			UntrustedMemo:        req.RemittanceInfo,
			OriginalCurrency:     req.Currency,
			AmountEurMinor:       amountEuro,
			ActivePhoneCall:      req.ActivePhoneCall,
			RemoteAccessDetected: req.RemoteAccessDetected,
		},
		PayerToPayeeInteraction: payerToPaye,
		KafkaTopic:              "cases.opened",
		KafkaCase:               caseByte,
	}

	outboxCtx, outboxSpan := tracer.Start(rootCtx, "cases.opened.publish")
	defer outboxSpan.End()

	payload, err := proto.Marshal(&value)
	if err != nil {
		err = failure.Wrap("yaotose.protobuf.envelope.marshal", err)
		errlog.Protobuf(outboxCtx, nil, "envelope_marshal", err)
		return
	}

	rows, err := queries.InsertCasesOpened(outboxCtx, db.InsertCasesOpenedParams{
		CaseID:     caseId,
		KafkaTopic: "cases.opened",
		KafkaCase:  caseByte,
		Payload:    payload,
		Status:     "PENDING",
	})
	if err != nil {
		err = failure.Wrap("yaotose.database.cases.opened.insert", err)
		errlog.Database(outboxCtx, nil, "cases_opened_insert", err)
		return
	}
	if rows == 0 {
		err = failure.Wrap("yaotose.database.cases.opened.rate.limit.check", failure.RateLimit())
		errlog.Resource(outboxCtx, nil, "cases_opened_rate_limit_check", failure.RateLimitError, err)
		return
	}

	tx.Commit(outboxCtx)

	record := &kgo.Record{
		Topic: "cases.opened",
		Key:   []byte(caseForm),
		Value: payload,
	}

	kafkaTimeout, kafkaCancel := context.WithTimeout(outboxCtx, 2*time.Second)
	defer kafkaCancel()

	if err := y.Kafka.ProduceSync(kafkaTimeout, record).FirstErr(); err != nil {
		err = failure.Wrap("yaotose.kafka.cases.opened.produce.sync", err)
		errlog.Kafka(outboxCtx, nil, "cases_opened_produce_sync", err)
		return
	} else {
		_ = queries.InsertCasesOpenedPublished(outboxCtx, caseId)
	}
}
