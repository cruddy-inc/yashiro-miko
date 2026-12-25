package casesopened

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"testing"
	db "tsubaki/internal/db/sqlc"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/twmb/franz-go/pkg/kgo"
)

type Service struct {
	Pool  *pgxpool.Pool
	Kafka *kgo.Client
}

func NewService(pool *pgxpool.Pool) *Service {
	return &Service{
		Pool: pool,
	}
}

func ShaNumber(caseId string) string {
	raw := sha256.Sum256([]byte(caseId))
	return hex.EncodeToString(raw[:])
}

func (s *Service) do() *CasesOpenedOutboxWorker {
	queries := db.New(s.Pool)

	return &CasesOpenedOutboxWorker{
		Queries: queries,
		Kafka:   s.Kafka,
	}
}

func (s *Service) insertCasesOpened(t *testing.T, caseId string) {
	t.Helper()
	ctx := context.Background()

	caseHash := ShaNumber(caseId)

	_, err := s.Pool.Exec(ctx, `
		INSERT INTO yaotose.cases_opened (
			case_id,
			kafka_topic,
			kafka_case,
			payload,
			status
		) VALUES (
			$1,
			'cases.opened',
			':3',
			'{"name": "Shiori Oumi"}',
			'PENDING'
		) ON CONFLICT (case_id) DO UPDATE SET 
			created_at = EXTRACT(EPOCH FROM now())::bigint WHERE cases_opened.created_at + 600 < EXTRACT(EPOCH FROM now())::bigint;
	`, caseHash)
	if err != nil {
		t.Fatalf("failed to insert cases opened: %v", err)
	}
}
