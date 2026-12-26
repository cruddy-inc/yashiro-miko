package decision

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"pkg/db_helper"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

type Service struct {
	router   http.Handler
	fixtures *dbhelper.Service
}

func NewService(router http.Handler, pool *pgxpool.Pool) *Service {
	return &Service{
		router:   router,
		fixtures: dbhelper.NewService(pool, nil, &dbhelper.Payer{PayerRawIban: payerRawIban}, &dbhelper.Payee{PayeeRawIban: payeeRawIban}),
	}
}

func (s *Service) do(t *testing.T, method string, endpoint string, payload any) *httptest.ResponseRecorder {
	var b io.Reader
	if payload != nil {
		bodyBytes, err := json.Marshal(payload)
		if err != nil {
			t.Fatalf("failed to marshal payload: %v", err)
		}
		b = bytes.NewReader(bodyBytes)
	}

	req := httptest.NewRequest(method, endpoint, b)
	w := httptest.NewRecorder()

	if b != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	s.router.ServeHTTP(w, req)
	return w
}

func (s *Service) insertCasesClosed(t *testing.T, caseId string, mlf bool) {
	ctx := context.Background()

	random := rand.Text()
	hash := sha256.Sum256([]byte(random))
	iban := hex.EncodeToString(hash[:])
	if mlf {
		iban = "bad_iban_12345"
	}

	err := s.fixtures.InsertClosedCase(ctx, caseId, iban, iban, []byte(`{"name": "Yaotose Hinako"}`), "CLOSED")
	if err != nil {
		t.Fatalf("failed to insert cases closed: %v", err)
	}
}
