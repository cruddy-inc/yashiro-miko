package decision

import (
	db "azami/internal/db/sqlc"
	"azami/internal/domain"
	"net/http"
	httphelper "pkg/http"
	"pkg/observability"
	"pkg/testenv"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
)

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

	queries := db.New(env.Pool)

	d := New(queries, env.Redis)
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

func TestApprove(t *testing.T) {

	healthyPayload := &domain.Decision{
		CaseID: "chick_fox_fish",
	}
	invalidPayload := healthyPayload
	invalidPayload.CaseID = "Clearly not a json payload"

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

			s.insertCasesClosed(t, tt.Payload.CaseID, false)

			w := s.do(t, http.MethodPost, "/azami/approve", tt.Payload)

			if w.Result().StatusCode != 200 {
				t.Fatalf("expected status code 200, got %d", w.Result().StatusCode)
			}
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

			s.insertCasesClosed(t, tt.Payload.CaseID, false)

			w := s.do(t, http.MethodPost, "/azami/refuse", tt.Payload)

			if w.Result().StatusCode != 200 {
				t.Fatalf("expected status code 200, got %d", w.Result().StatusCode)
			}
		})
	}
}
