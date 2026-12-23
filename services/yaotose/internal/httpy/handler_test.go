package httpy

import (
	"net/http"
	httphelper "pkg/http"
	"pkg/intercept"
	"pkg/observability"
	"pkg/testenv"
	"testing"
	"time"
	tsdomain "tsubaki/domain"
	db "yaotose/internal/db/sqlc"
	"yaotose/internal/domain"
	"yaotose/internal/rules"

	"github.com/go-chi/chi/v5"
)

func h(t *testing.T) *Service {
	t.Helper()
	env, err := testenv.NewEnv()
	if err != nil {
		t.Fatalf("failed to create test environment: %v", err)
	}
	t.Cleanup(func() {
		if err := env.Close(); err != nil {
			t.Errorf("failed to close test environment: %v", err)
		}
	})

	queries := db.New(env.Pool)
	engine, err := rules.NewEngine("yaotose_test")
	if err != nil {
		t.Fatalf("failed to create go-cel engine: %v", err)
	}
	y := New(intercept.LoadFunc[tsdomain.Reroll](func() *tsdomain.Reroll {
		return &tsdomain.Reroll{
			CurrentSecretKey:  "7c8f2b4a1e9d3c5b8f0a2d4e6f1b3c5a7e9d1b3c5a7e9d1b3c5a7e9d1b3c5a7e",
			PreviousSecretKey: "6d2f9b4c1a8e7f305d2c9b6a4e1f8d703c5a2e9b7d4f1c806a3e5b2d9c7f4108",
			Version:           "k3",
			UpdatedAt:         time.Now(),
			ExpiresAt:         time.Now().Add(720 * time.Hour).Unix(),
		}
	}), env.Redis, queries, env.Pool, engine, env.Kafka, intercept.LoadFunc[tsdomain.Currency](func() *tsdomain.Currency {
		return &tsdomain.Currency{
			Rate: map[string]float64{
				"EUR": 1.0,
			},
			UpdatedAt: time.Now().String(),
		}
	}))

	reg := observability.NewMetricsRegistry()
	wrap := httphelper.NewHandler(reg)
	r := chi.NewRouter()
	r.Group(func(r chi.Router) {
		r.Route("/yaotose", func(r chi.Router) {
			r.Post("/incoming", wrap.WrapHttp("yaotose_incoming", y.IncomingTransaction))
		})
	})

	return NewService(r, env.Redis, env.Kafka, env.Pool)
}

func TestIncomingTransaction(t *testing.T) {
	s := h(t)

	payerMimi, payeeSheena := s.NormalizeToIban("mimi12345678900", "sheena123456789")
	payerShiori, payeeMiko := s.NormalizeToIban("shiori123456789", "miko12345678900")
	_, payeeNew := s.NormalizeToIban("airi12345678900", "hinako123456789")

	s.insertBlacklist(t, payeeMiko, true)

	// Equivalent of 1,20 euros (Gyahaha...poor Mimi)
	s.insertPayerPayee(t, payerMimi, payeeSheena, 120, 10, 10)

	basePayload := func(payer, payee string) domain.IncomingPayment {
		return domain.IncomingPayment{
			TenantID:  "12345",
			Amount:    "1.20",
			Currency:  "EUR",
			PayerIban: payer,
			PayeeIban: payee,
			Segment:   "RETAIL",
		}
	}
	holdPayload := basePayload(payerMimi, payeeNew)
	holdPayload.ActivePhoneCall = true
	holdPayload.RemoteAccessDetected = true
	invalidIBANPayload := basePayload(payerMimi, "invalid!")
	unknownCurrencyPayload := basePayload(payerMimi, payeeSheena)
	unknownCurrencyPayload.Currency = "XXX"

	test := []struct {
		Name            string
		ExpectedFailure bool
		Payload         any
	}{
		{
			Name:    "known payee is allowed",
			Payload: basePayload(payerMimi, payeeSheena),
		},
		{
			Name:    "suspicious new payee is held",
			Payload: holdPayload,
		},
		{
			Name:            "blacklisted payee is rejected",
			ExpectedFailure: true,
			Payload:         basePayload(payerShiori, payeeMiko),
		},
		{
			Name:            "invalid iban is rejected",
			ExpectedFailure: true,
			Payload:         invalidIBANPayload,
		},
		{
			Name:            "unknown currency is rejected",
			ExpectedFailure: true,
			Payload:         unknownCurrencyPayload,
		},
		{
			Name:            "invalid request type is rejected",
			ExpectedFailure: true,
			Payload:         map[string]any{"tenant_id": "12345", "payer_iban": 123},
		},
	}

	for _, tt := range test {
		t.Run(tt.Name, func(t *testing.T) {
			w := s.do(t, http.MethodPost, "/yaotose/incoming", tt.Payload)
			if tt.ExpectedFailure && w.Code == http.StatusOK {
				t.Fatalf("expected failure but got success")
			}
			if !tt.ExpectedFailure && w.Code != http.StatusOK {
				t.Fatalf("expected success but got failure: %v", w.Body.String())
			}
		})
	}
}
