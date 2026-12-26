package casesclosed

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"pkg/db_helper"
	"testing"
	db "tsubaki/internal/db/sqlc"

	"github.com/jackc/pgx/v5/pgxpool"
)

type Service struct {
	fixtures *dbhelper.Service
}

func NewService(pool *pgxpool.Pool) *Service {
	return &Service{
		fixtures: dbhelper.NewService(pool, nil, nil, nil),
	}
}

func (s *Service) do() *CasesClosedWorker {
	queries := db.New(s.fixtures.Pool)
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

	err := s.fixtures.InsertClosedCase(ctx, shaCase, "mimi12345", "sheena12345", []byte(`{"appearance": "extremely cute"}`), "PENDING")
	if err != nil {
		t.Fatalf("failed to insert updated cases closed: %v", err)
	}

}
