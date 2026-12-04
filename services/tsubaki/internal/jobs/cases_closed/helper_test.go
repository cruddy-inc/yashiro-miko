package casesclosed

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"testing"
	db "tsubaki/internal/db/sqlc"

	"github.com/jackc/pgx/v5/pgxpool"
)

type Service struct {
	Pool *pgxpool.Pool
}

func NewService(pool *pgxpool.Pool) *Service {
	return &Service{
		Pool: pool,
	}
}

func (s *Service) do() *CasesClosedWorker {
	queries := db.New(s.Pool)
	return &CasesClosedWorker{
		Queries: queries,
	}
}

func ShaNumber(caseId string) string {
	raw := sha256.Sum256([]byte(caseId))
	return hex.EncodeToString(raw[:])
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
