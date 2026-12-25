package grpc

import (
	"context"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"log/slog"
	"pkg/crypto"
	"pkg/errlog"
	"pkg/failure"
	"pkg/observability"
	"time"
	db "tsubaki/internal/db/sqlc"
	mikov1 "tsubaki/internal/gen/miko/v1"

	"github.com/jackc/pgx/v5"
	"go.opentelemetry.io/otel"
)

func (t *Tsubaki) GetRiskContext(ctx context.Context, req *mikov1.GetRiskContextRequest) (*mikov1.FraudEnrichmentContextResponse, error) {
	start := time.Now()
	resp, failed, err := t.riskContext(ctx, req)
	t.Metrics.Observe(start, failed)
	return resp, err
}

func (t *Tsubaki) riskContext(ctx context.Context, req *mikov1.GetRiskContextRequest) (*mikov1.FraudEnrichmentContextResponse, bool, error) {
	tracer := otel.Tracer("tsubaki/internal/grpc")

	log := slog.With(slog.String("op", "risk_context"))
	ctx = observability.SetLogger(ctx, log)

	rootCtx, rootSpan := tracer.Start(ctx, "risk.context.start")
	defer rootSpan.End()

	verifyCtx, verifySpan := tracer.Start(rootCtx, "risk.context.verify")
	defer verifySpan.End()
	if req.PayeeHashedIban == "" || req.PayerHashedIban == "" {
		err := failure.EmptyValue("iban_hash")
		err = failure.Wrap("tsubaki.grpc.iban.hash.check", err)
		errlog.Resource(verifyCtx, nil, "iban_hash_check", failure.EmptyValueError, err)
		return nil, false, err
	}

	normalizeCtx, normalizeSpan := tracer.Start(rootCtx, "risk.context.iban.hash.normalize")
	defer normalizeSpan.End()
	payeeCipherBytes, err := base64.StdEncoding.DecodeString(req.PayeeHashedIban)
	if err != nil {
		err = failure.Wrap("tsubaki.grpc.payee.iban.hash.cipher.decode", err)
		errlog.Resource(normalizeCtx, nil, "payee_iban_hash_cipher_decode", failure.MalformedError, err)
		return nil, false, err
	}

	payerCipherBytes, err := base64.StdEncoding.DecodeString(req.PayerHashedIban)
	if err != nil {
		err = failure.Wrap("tsubaki.grpc.payer.iban.hash.cipher.decode", err)
		errlog.Resource(normalizeCtx, nil, "payer_iban_hash_cipher_decode", failure.MalformedError, err)
		return nil, false, err
	}

	secretKey, err := hex.DecodeString(t.SecretKey)
	if err != nil {
		err = failure.Wrap("tsubaki.grpc.secret.key.decode", err)
		return nil, errlog.Internal(normalizeCtx, nil, "secret_key_decode", failure.InternalGeneralError, err), err
	}

	payeeRawIban, err := crypto.Decrypt(string(secretKey), payeeCipherBytes)
	if err != nil {
		err = failure.Wrap("tsubaki.grpc.payee.iban.hash.decrypt", err)
		errlog.Resource(normalizeCtx, nil, "payee_iban_hash_decrypt", failure.MalformedError, err)
		return nil, false, err
	}
	payerRawIban, err := crypto.Decrypt(string(secretKey), payerCipherBytes)
	if err != nil {
		err = failure.Wrap("tsubaki.grpc.payer.iban.hash.decrypt", err)
		errlog.Resource(normalizeCtx, nil, "payer_iban_hash_decrypt", failure.MalformedError, err)
		return nil, false, err
	}

	databaseCtx, databaseSpan := tracer.Start(rootCtx, "risk.context.database.fetch")
	defer databaseSpan.End()

	var payeePr *db.GetPayeeProfileRow
	if payeeProfile, err := t.Queries.GetPayeeProfile(databaseCtx, payeeRawIban); err == nil {
		payeePr = &payeeProfile
	} else if !errors.Is(err, pgx.ErrNoRows) {
		err = failure.Wrap("tsubaki.database.payee.profile.fetch", err)
		return nil, errlog.Database(databaseCtx, nil, "payee_profile_fetch", err), err
	}

	var payerSecCon *db.GetPayerSecurityContextRow
	if payerSecurityContext, err := t.Queries.GetPayerSecurityContext(databaseCtx, payerRawIban); err == nil {
		payerSecCon = &payerSecurityContext
	} else if !errors.Is(err, pgx.ErrNoRows) {
		err = failure.Wrap("tsubaki.database.payer.security.context.fetch", err)
		return nil, errlog.Database(databaseCtx, nil, "payer_security_context_fetch", err), err
	}

	var payeeNb *db.GetPayeeNeighborhoodRow
	if payeeNeighborhood, err := t.Queries.GetPayeeNeighborhood(databaseCtx, db.GetPayeeNeighborhoodParams{
		PayeeIban: payeeRawIban,
		PayerIban: payerRawIban,
	}); err == nil {
		if payeeNeighborhood.PayeeExists && payeeNeighborhood.PayerExists {
			payeeNb = &payeeNeighborhood
		}
	} else if !errors.Is(err, pgx.ErrNoRows) {
		err = failure.Wrap("tsubaki.database.payee.neighborhood.fetch", err)
		return nil, errlog.Database(databaseCtx, nil, "payee_neighborhood_fetch", err), err
	}

	var mikoPP *mikov1.PayeeProfile
	var mikoPSC *mikov1.PayerSecurityContext
	var mikoPN *mikov1.PayeeNeighborhood

	if payeePr != nil {
		mikoPP = &mikov1.PayeeProfile{
			PayeeIdentifierHash:          req.PayeeHashedIban,
			AccountAgeDays:               payeePr.AccountAgeDays,
			IsPep:                        payeePr.IsPep,
			UniqueInboundSenders_24H:     int32(payeePr.UniqueInboundSenders),
			UniqueOutboundRecipients_24H: int32(payeePr.UniqueOutboundReceivers),
			TotalInboundVolume_24HMinor:  payeePr.TotalInboundVolume,
			TotalOutboundVolume_24HMinor: payeePr.TotalOutboundVolume,
			OutboundToInboundRatio_24H:   float32(payeePr.OutboundToInboundRatio),
		}
	}

	if payerSecCon != nil {
		mikoPSC = &mikov1.PayerSecurityContext{
			IsTrustedDevice:        payerSecCon.IsTrusted,
			IsProxySession:         payerSecCon.IsProxy,
			IpCountryMismatch:      payerSecCon.IpCountryMismatch,
			PhoneChangedLast_72H:   payerSecCon.PhoneChanged,
			EmailChangedLast_72H:   payerSecCon.EmailChanged,
			FailedAuthAttempts_24H: int32(payerSecCon.FailedAuthAttempts),
			PasswordResetLast_24H:  payerSecCon.PasswordReset,
		}
	}

	if payeeNb != nil {
		mikoPN = &mikov1.PayeeNeighborhood{
			CounterpartySummary: &mikov1.CounterpartySummary{
				TotalVolumeTransferredMinor: payeeNb.TotalVolumeTransferredMinor,
				TransactionCount:            int32(payeeNb.TransactionCount),
			},
			SharesDeviceWithPayer:   payeeNb.SharesDeviceWithPayer,
			SharesIpSubnetWithPayer: payeeNb.SharesIpSubnetWithPayer,
		}
	}

	return &mikov1.FraudEnrichmentContextResponse{
		PayeeProfile:      mikoPP,
		PayerSecurity:     mikoPSC,
		PayeeNeighborhood: mikoPN,
	}, false, nil
}
