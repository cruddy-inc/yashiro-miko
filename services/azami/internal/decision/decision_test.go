package decision

import (
	"azami/internal/domain"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"pkg/crypto"
	"pkg/db_helper"
	azamiv1 "pkg/gen/azami/v1"
	httphelper "pkg/http"
	"pkg/intercept"
	"pkg/observability"
	"pkg/testenv"
	"strings"
	"testing"
	"time"
	tsdomain "tsubaki/domain"

	"github.com/go-chi/chi/v5"
	"google.golang.org/protobuf/proto"
)

var secretKey = dbhelper.SecretGenerator()

func ar(t *testing.T) *Service {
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

	d := New(env.Pool, env.Redis, intercept.LoadFunc[tsdomain.Reroll](func() *tsdomain.Reroll {
		return &tsdomain.Reroll{
			CurrentSecretKey: secretKey,
		}
	}))
	reg := observability.NewMetricsRegistry()
	wrap := httphelper.NewHandler(reg)
	r := chi.NewRouter()

	r.Group(func(r chi.Router) {
		r.Route("/azami", func(r chi.Router) {
			r.Post("/approve", wrap.WrapHttp("azami_approve", d.Approve))
			r.Post("/refuse", wrap.WrapHttp("azami_refuse", d.Refuse))
		})
	})

	return NewService(r, env.Pool)
}

var payerRawIban = "IT53B872179390683191GCNOA8IO8NRL"
var payeeRawIban = "IT18B872178055764851K0IYGXXLUZ5R"

func ptr[T any](v T) *T {
	return &v
}

func (s *Service) InsertAccounts(t *testing.T) {
	t.Helper()
	helper := s.fixtures
	payer, payee := helper.Payer, helper.Payee
	payer.PayerCustomerId, payee.PayeeCustomerId = helper.InsertCustomer(false)
	if payer.PayerCustomerId == nil || payee.PayeeCustomerId == nil {
		t.Fatal("failed to insert customers")
	}
	payerID, payeeID := helper.InsertAccounts()
	if payerID == nil || payeeID == nil {
		t.Fatal("failed to insert accounts")
	}
}

func healthyPayload(t *testing.T) *domain.Decision {

	key, err := hex.DecodeString(secretKey)
	if err != nil {
		t.Fatal(err)
	}
	encrypt := func(iban string) string {
		ciphertext, err := crypto.EncryptVaultIban(key, iban)
		if err != nil {
			t.Fatal(err)
		}
		return base64.StdEncoding.EncodeToString(ciphertext)
	}
	pay := &azamiv1.AnalystCaseResponse{
		Status: "OPEN",
		General: &azamiv1.GeneralSection{
			CaseId:              "chick_fox_fish",
			TenantId:            "12345",
			PayerIbanHash:       dbhelper.NewServiceCrypto(payerRawIban, secretKey).HMAC(),
			PayeeIbanHash:       dbhelper.NewServiceCrypto(payeeRawIban, secretKey).HMAC(),
			PayerIbanCiphertext: encrypt(payerRawIban),
			PayeeIbanCiphertext: encrypt(payeeRawIban),
			FinalDecision:       "",
			Risk:                "",
			DecidedAt:           time.Now().Format(time.DateOnly),
		},
		Yaotose: &azamiv1.YaotoseSection{
			Decision:        "",
			TriggeredRules:  nil,
			AmountEuroMinor: 25000,
			Scheme:          ptr("INTERNAL"),
			RemittanceInfo:  ptr("Order #12345"),
			DecidedAt:       time.Now().Format(time.DateOnly),
		},
		Miko: &azamiv1.MikoSection{
			Degraded: true,
		},
	}

	payload, err := proto.Marshal(pay)
	if err != nil {
		t.Fatalf("failed to marshal payload: %v", err)
	}

	return &domain.Decision{
		CaseID:  "chick_fox_fish",
		Payload: payload,
	}
}

func TestApprove(t *testing.T) {
	healthyPayload := healthyPayload(t)
	invalidPayload := &domain.Decision{
		CaseID:  "Clearly not a json payload",
		Payload: healthyPayload.Payload,
	}

	test := []struct {
		Name            string
		Payload         *domain.Decision
		ExpectedFailure bool
	}{
		{
			Name:            "Successfully approving case",
			Payload:         healthyPayload,
			ExpectedFailure: false,
		},
		{
			Name:            "Failing due to missing payload",
			Payload:         nil,
			ExpectedFailure: true,
		},
		{
			Name:            "Failing due to invalid payload",
			Payload:         invalidPayload,
			ExpectedFailure: true,
		},
		{
			Name:            "MALFORMED: Failing due to malformed database data",
			Payload:         healthyPayload,
			ExpectedFailure: true,
		},
	}

	for _, tt := range test {
		t.Run(tt.Name, func(t *testing.T) {
			s := ar(t)

			if tt.ExpectedFailure {
				if strings.HasPrefix(tt.Name, "MALFORMED:") {
					s.insertCasesClosed(t, tt.Payload.CaseID, true)
				}
				w := s.do(t, http.MethodPost, "/azami/approve", tt.Payload)
				if w.Result().StatusCode == 200 {
					t.Fatalf("expected error, got status code 200")
				}
				return
			}

			s.InsertAccounts(t)
			s.storeApproval(t, tt.Payload.Payload)
			w := s.do(t, http.MethodPost, "/azami/approve", &domain.Decision{CaseID: tt.Payload.CaseID})
			var response map[string]string
			if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &response) != nil || response["status"] != "APPROVED" || response["case_id"] != tt.Payload.CaseID {
				t.Fatalf("unexpected approval response: %d %s", w.Code, w.Body.String())
			}
			s.checkApproval(t, 25000, 1)
		})
	}
}

func TestRefuse(t *testing.T) {
	healthyPayload := &domain.Decision{
		CaseID: "chick_fox_fish",
	}
	invalidPayload := &domain.Decision{
		CaseID: "Clearly not a json payload",
	}

	test := []struct {
		Name            string
		Payload         *domain.Decision
		ExpectedFailure bool
	}{
		{
			Name:            "Successfully refusing case",
			Payload:         healthyPayload,
			ExpectedFailure: false,
		},
		{
			Name:            "Failing due to missing payload",
			Payload:         nil,
			ExpectedFailure: true,
		},
		{
			Name:            "Failing due to invalid payload",
			Payload:         invalidPayload,
			ExpectedFailure: true,
		},
	}

	for _, tt := range test {
		t.Run(tt.Name, func(t *testing.T) {
			s := ar(t)

			if tt.ExpectedFailure {
				w := s.do(t, http.MethodPost, "/azami/refuse", tt.Payload)
				if w.Result().StatusCode == 200 {
					t.Fatalf("expected error, got status code 200")
				}
				return
			}

			s.InsertAccounts(t)
			s.insertCasesClosed(t, tt.Payload.CaseID, false)

			w := s.do(t, http.MethodPost, "/azami/refuse", tt.Payload)

			if w.Result().StatusCode != 200 {
				t.Fatalf("expected status code 200, got %d", w.Result().StatusCode)
			}
		})
	}
}

func (s *Service) storeApproval(t *testing.T, payload []byte) {
	t.Helper()
	err := s.fixtures.InsertClosedCase(t.Context(), "chick_fox_fish", dbhelper.NewServiceCrypto(payerRawIban, secretKey).HMAC(), dbhelper.NewServiceCrypto(payeeRawIban, secretKey).HMAC(), payload, "CLOSED")
	if err != nil {
		t.Fatal(err)
	}
}

func (s *Service) checkApproval(t *testing.T, balance, count int64) {
	t.Helper()
	got, debits, history, err := s.fixtures.ApprovalState(t.Context(), payerRawIban, payeeRawIban, dbhelper.NewServiceCrypto(payerRawIban, secretKey).HMAC(), dbhelper.NewServiceCrypto(payeeRawIban, secretKey).HMAC())
	if err != nil {
		t.Fatal(err)
	}
	if got != balance || debits != count || history != count {
		t.Fatalf("balance %d, debits %d, history %d", got, debits, history)
	}
}

func TestApprovalFailure(t *testing.T) {
	for _, name := range []string{"HMAC instead of ciphertext", "invalid scheme rolls back history"} {
		t.Run(name, func(t *testing.T) {
			s := ar(t)
			s.InsertAccounts(t)
			req := healthyPayload(t)
			var payload azamiv1.AnalystCaseResponse
			if err := proto.Unmarshal(req.Payload, &payload); err != nil {
				t.Fatal(err)
			}
			if name == "HMAC instead of ciphertext" {
				payload.General.PayerIbanCiphertext = payload.General.PayerIbanHash
			} else {
				payload.Yaotose.Scheme = ptr("INVALID")
			}
			data, err := proto.Marshal(&payload)
			if err != nil {
				t.Fatal(err)
			}
			s.storeApproval(t, data)
			w := s.do(t, http.MethodPost, "/azami/approve", req)
			if w.Code < 400 {
				t.Fatalf("expected approval failure, got %d", w.Code)
			}
			s.checkApproval(t, 50000, 0)
		})
	}
}
