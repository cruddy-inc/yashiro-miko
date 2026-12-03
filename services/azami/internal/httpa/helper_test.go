package httpa

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/bytedance/sonic"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Service struct {
	router http.Handler
	Pool   *pgxpool.Pool
}

func NewService(pool *pgxpool.Pool, router http.Handler) *Service {
	return &Service{
		router: router,
		Pool:   pool,
	}
}

func ShaNumber(caseId string) string {
	raw := sha256.Sum256([]byte(caseId))
	return hex.EncodeToString(raw[:])
}

func (s *Service) do(t *testing.T, method string, endpoint string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var rd io.Reader
	if body != nil {
		b, err := sonic.Marshal(body)
		if err != nil {
			t.Fatalf("marshal body error: %v", err)
		}
		rd = bytes.NewReader(b)
	}

	req := httptest.NewRequest(method, endpoint, rd)
	w := httptest.NewRecorder()

	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	s.router.ServeHTTP(w, req)
	return w
}

func (s *Service) insertCasesClosed(t *testing.T, caseId string) {
	ctx := context.Background()

	shaCase := ShaNumber(caseId)

	_, err := s.Pool.Exec(ctx, `
			INSERT INTO azami.cases_closed (
				case_id,
				tenant_id,
				payer_iban_hash,
				payee_iban_hash,
				payload,
				status,
				created_at
			) VALUES (
				$1,
				'12345',
				'mimi12345',
				'sheena12345',
				'{"appearance": "extremely cute"}',
				'PENDING',
				CURRENT_TIMESTAMP
			);
		`, shaCase)
	if err != nil {
		t.Fatalf("failed to insert updated cases closed: %v", err)
	}

}
