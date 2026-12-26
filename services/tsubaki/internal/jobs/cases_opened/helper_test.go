package casesopened

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"pkg/db_helper"
	"testing"
	db "tsubaki/internal/db/sqlc"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/twmb/franz-go/pkg/kgo"
)

type Service struct {
	fixtures *dbhelper.Service
	Kafka    *kgo.Client
}

func NewService(pool *pgxpool.Pool) *Service {
	return &Service{
		fixtures: dbhelper.NewService(pool, nil, nil, nil),
	}
}

func ShaNumber(caseId string) string {
	raw := sha256.Sum256([]byte(caseId))
	return hex.EncodeToString(raw[:])
}

func (s *Service) do() *CasesOpenedOutboxWorker {
	queries := db.New(s.fixtures.Pool)

	return &CasesOpenedOutboxWorker{
		Queries: queries,
		Kafka:   s.Kafka,
	}
}

func (s *Service) insertCasesOpened(t *testing.T, caseId string) {
	t.Helper()
	ctx := context.Background()

	caseHash := ShaNumber(caseId)

	err := s.fixtures.InsertOpenedCase(ctx, caseHash)
	if err != nil {
		t.Fatalf("failed to insert cases opened: %v", err)
	}
}
