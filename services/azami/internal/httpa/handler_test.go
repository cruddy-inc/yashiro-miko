package httpa

import (
	db "azami/internal/db/sqlc"
	"net/http"
	"pkg/testenv"
	"testing"

	"github.com/bytedance/sonic"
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

	a := New(queries)

	r := chi.NewRouter()
	r.Group(func(r chi.Router) {
		r.Route("/azami", func(r chi.Router) {
			r.Post("/poll", a.CasesClosedHandler)
		})
	})

	return NewService(env.Pool, r)
}

type Payload struct {
	Appearance string `json:"appearance"`
}

func TestCasesClosedHandler(t *testing.T) {
	cleanPayload := Payload{
		Appearance: "extremely cute",
	}

	p, err := sonic.Marshal(cleanPayload)
	if err != nil {
		t.Fatalf("failed to marshal payload: %v", err)
	}

	mimi := ShaNumber("mimi")
	casePayload := &db.GetUpdatedCasesClosedRow{
		CaseID:  mimi,
		Payload: p,
		Status:  "PENDING",
	}
	invalidPayload := casePayload
	invalidPayload.Payload = []byte("invalid payload")

	test := []struct {
		Name            string
		ExpectedPayload *db.GetUpdatedCasesClosedRow
	}{
		{
			Name:            "Successfully manage to update data",
			ExpectedPayload: casePayload,
		},
		{
			Name:            "Fail due to invalid payload",
			ExpectedPayload: invalidPayload,
		},
		{
			Name:            "Fail due to missing data",
			ExpectedPayload: nil,
		},
	}

	for _, tt := range test {
		if tt.ExpectedPayload == nil {
			t.Run(tt.Name, func(t *testing.T) {
				s := h(t)
				w := s.do(t, http.MethodPost, "/azami/poll", nil)
				if w.Code != http.StatusNoContent {
					t.Fatalf("expected status code %d, got %d", http.StatusNoContent, w.Code)
				}
			})
		}
		if tt.ExpectedPayload != nil {
			t.Run(tt.Name, func(t *testing.T) {
				s := h(t)
				s.insertCasesClosed(t, "mimi")

				w := s.do(t, http.MethodPost, "/azami/poll", tt.ExpectedPayload)
				if w.Code != http.StatusOK {
					t.Fatalf("expected status code %d, got %d", http.StatusOK, w.Code)
				}
			})
		}
	}
}
