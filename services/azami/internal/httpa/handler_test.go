package httpa

import (
	db "azami/internal/db/sqlc"
	"bytes"
	"context"
	"net/http"
	azamiv1 "pkg/gen/azami/v1"
	httphelper "pkg/http"
	"pkg/observability"
	"pkg/testenv"
	"testing"

	"github.com/go-chi/chi/v5"
	"google.golang.org/protobuf/proto"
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

	reg := observability.NewMetricsRegistry()
	wrap := httphelper.NewHandler(reg)
	r := chi.NewRouter()
	r.Group(func(r chi.Router) {
		r.Route("/azami", func(r chi.Router) {
			r.Post("/poll", wrap.WrapHttp("azami_poll", a.CasesClosedHandler))
		})
	})

	return NewService(env.Pool, r)
}

func TestCasesClosedHandler(t *testing.T) {
	mimi := ShaNumber("mimi")
	p, err := proto.Marshal(&azamiv1.AnalystCaseResponse{
		Status: "OPEN",
		General: &azamiv1.GeneralSection{
			CaseId: mimi,
		},
	})
	if err != nil {
		t.Fatalf("failed to marshal payload: %v", err)
	}

	casePayload := &db.GetUpdatedCasesClosedRow{
		CaseID:  mimi,
		Payload: p,
		Status:  "OPEN",
	}
	invalidPayload := casePayload
	invalidPayload.Payload = []byte{0xff}

	test := []struct {
		Name            string
		ExpectedPayload *db.GetUpdatedCasesClosedRow
		ExpectedStatus  string
	}{
		{
			Name:            "Successfully manage to update data",
			ExpectedPayload: casePayload,
			ExpectedStatus:  "CLOSED",
		},
		{
			Name:            "Returns opaque payload bytes unchanged",
			ExpectedPayload: invalidPayload,
			ExpectedStatus:  "CLOSED",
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
				s.insertCasesClosed(t, "mimi", tt.ExpectedPayload.Payload)

				w := s.do(t, http.MethodPost, "/azami/poll", nil)
				if w.Code != http.StatusOK {
					t.Fatalf("expected status code %d, got %d", http.StatusOK, w.Code)
				}
				if got := w.Header().Get("Content-Type"); got != "application/x-protobuf" {
					t.Fatalf("expected content type %q, got %q", "application/x-protobuf", got)
				}
				if !bytes.Equal(w.Body.Bytes(), tt.ExpectedPayload.Payload) {
					t.Fatal("expected response body to contain the stored protobuf payload")
				}

				var status string
				err := s.Pool.QueryRow(context.Background(),
					"SELECT status FROM azami.cases_closed WHERE case_id = $1",
					tt.ExpectedPayload.CaseID,
				).Scan(&status)
				if err != nil {
					t.Fatalf("failed to get cases closed status: %v", err)
				}
				if status != tt.ExpectedStatus {
					t.Fatalf("expected status %q, got %q", tt.ExpectedStatus, status)
				}
			})
		}
	}
}
