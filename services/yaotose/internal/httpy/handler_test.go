package httpy

import (
	"net/http"
	"pkg/testenv"
	"testing"
	"time"
	tsdomain "tsubaki/domain"
	db "yaotose/internal/db/sqlc"
	"yaotose/internal/domain"
	"yaotose/internal/rules"

	"github.com/go-chi/chi/v5"
)

type currency struct{}
type reroll struct{}

func (reroll) Load() *tsdomain.Reroll {
	return &tsdomain.Reroll{
		CurrentSecretKey:  "7c8f2b4a1e9d3c5b8f0a2d4e6f1b3c5a7e9d1b3c5a7e9d1b3c5a7e9d1b3c5a7e",
		PreviousSecretKey: "6d2f9b4c1a8e7f305d2c9b6a4e1f8d703c5a2e9b7d4f1c806a3e5b2d9c7f4108",
		Version:           "k3",
		UpdatedAt:         time.Now(),
		ExpiresAt:         time.Now().Add(720 * time.Hour).Unix(),
	}
}

func (currency) Load() *tsdomain.Currency {
	return &tsdomain.Currency{
		Rate: map[string]float64{
			"AED": 4.0084,
			"AUD": 1.640675,
			"BDT": 136.86,
			"BGN": 1.95583,
			"BWP": 15.546,
			"CAD": 1.55637,
			"CHF": 0.916085,
			"CLP": 1127.76,
			"CNY": 7.274781,
			"CRC": 483.6,
			"CZK": 24.32775,
			"DKK": 7.473805,
			"EGP": 59.273,
			"EUR": 1.0,
			"GBP": 0.834745,
			"GEL": 2.820275,
			"GHS": 12.972,
			"HKD": 8.55597,
			"HUF": 368.242,
			"IDR": 20036.1,
			"ILS": 3.54919,
			"INR": 100.861,
			"JPY": 174.3775,
			"KES": 141.99,
			"KRW": 1447.08,
			"LKR": 363.38,
			"MAD": 10.9737,
			"MXN": 21.36944,
			"MYR": 4.498,
			"NGN": 1494.1,
			"NOK": 10.6928,
			"NPR": 160.958,
			"NZD": 2.006475,
			"PHP": 69.629,
			"PKR": 301.3462,
			"PLN": 4.45527,
			"RON": 5.343994,
			"SEK": 11.18283,
			"SGD": 1.4084,
			"THB": 36.932,
			"TRY": 55.5479,
			"TZS": 2930.9,
			"UAH": 49.1796,
			"UGX": 4706.0,
			"USD": 1.0917,
			"UYU": 44.4,
			"VND": 28204.0,
			"XOF": 655.957,
			"ZAR": 18.87602,
			"ZMW": 22.831,
		},
		UpdatedAt: time.Now(),
	}
}

func h(t *testing.T) *Service {
	t.Helper()
	pool, rdb, kfk := testenv.NewEnv(t)

	queries := db.New(pool)
	engine, err := rules.NewEngine()
	if err != nil {
		t.Fatalf("failed to create go-cel engine: %v", err)
	}
	y := New(reroll{}, rdb, queries, pool, engine, kfk, currency{})

	r := chi.NewRouter()
	r.Group(func(r chi.Router) {
		r.Route("/yaotose", func(r chi.Router) {
			r.Post("/incoming", y.IncomingTransaction)
		})
	})

	return NewService(r, rdb, kfk, pool)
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
