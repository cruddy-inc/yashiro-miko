package grpc

import (
	"context"
	"encoding/base64"
	"encoding/hex"
	"pkg/db_helper"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"pkg/crypto"
	db "tsubaki/internal/db/sqlc"
	mikov1 "tsubaki/internal/gen/miko/v1"
)

type Service struct {
	fixtures  *dbhelper.Service
	SecretKey string
}

func NewService(pool *pgxpool.Pool, secretKey string) *Service {
	return &Service{
		fixtures:  dbhelper.NewService(pool, nil, nil, nil),
		SecretKey: secretKey,
	}
}

func (s *Service) do(t *testing.T, request *mikov1.GetRiskContextRequest) (*mikov1.FraudEnrichmentContextResponse, error) {
	t.Helper()
	return New(db.New(s.fixtures.Pool), s.SecretKey).GetRiskContext(context.Background(), request)
}

func (s *Service) GetPayloadIban(t *testing.T, iban string) string {
	t.Helper()

	secretKey, err := hex.DecodeString(s.SecretKey)
	if err != nil {
		t.Fatalf("failed to decode secret key: %v", err)
	}

	ciphertext, err := crypto.EncryptVaultIban(secretKey, iban)
	if err != nil {
		t.Fatalf("failed to encrypt IBAN: %v", err)
	}

	return base64.StdEncoding.EncodeToString(ciphertext)
}

func (s *Service) insertCustomerAndAccount(t *testing.T, name, iban string) (pgtype.UUID, pgtype.UUID) {
	t.Helper()

	customerID, accountID, err := s.fixtures.InsertVerifiedAccount(context.Background(), name, iban)
	if err != nil {
		t.Fatalf("failed to insert customer and account: %v", err)
	}
	return customerID, accountID
}

func (s *Service) insertTransaction(t *testing.T, accountID pgtype.UUID, payerIban string, num int) {
	t.Helper()

	for i := 0; i < num; i++ {
		err := s.fixtures.InsertInboundCredit(context.Background(), accountID, payerIban, int64((i+1)*1000))
		if err != nil {
			t.Fatalf("failed to insert test transaction: %v", err)
		}
	}
}
