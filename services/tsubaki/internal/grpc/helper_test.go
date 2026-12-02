package grpc

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"io"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	db "tsubaki/internal/db/sqlc"
	mikov1 "tsubaki/internal/gen/miko/v1"
)

type Service struct {
	Pool      *pgxpool.Pool
	SecretKey string
}

func NewService(pool *pgxpool.Pool, secretKey string) *Service {
	return &Service{
		Pool:      pool,
		SecretKey: secretKey,
	}
}

func (s *Service) do(t *testing.T, request *mikov1.GetRiskContextRequest) (*mikov1.FraudEnrichmentContextResponse, error) {
	t.Helper()
	return New(db.New(s.Pool), s.SecretKey).RiskContext(context.Background(), request)
}

func (s *Service) GetPayloadIban(t *testing.T, iban string) string {
	t.Helper()

	secretKey, err := hex.DecodeString(s.SecretKey)
	if err != nil {
		t.Fatalf("failed to decode secret key: %v", err)
	}

	block, err := aes.NewCipher(secretKey)
	if err != nil {
		t.Fatalf("failed to create AES cipher: %v", err)
	}

	aesgcm, err := cipher.NewGCM(block)
	if err != nil {
		t.Fatalf("failed to create AES-GCM cipher: %v", err)
	}

	nonce := make([]byte, aesgcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		t.Fatalf("failed to create AES-GCM nonce: %v", err)
	}

	ciphertext := aesgcm.Seal(nonce, nonce, []byte(iban), nil)
	return base64.StdEncoding.EncodeToString(ciphertext)
}

func (s *Service) insertCustomerAndAccount(t *testing.T, name, iban string) (pgtype.UUID, pgtype.UUID) {
	t.Helper()

	customerID := pgtype.UUID{Bytes: uuid.New(), Valid: true}
	accountID := pgtype.UUID{Bytes: uuid.New(), Valid: true}

	_, err := s.Pool.Exec(context.Background(), `
		INSERT INTO bank.customers (
			customer_id,
			customer_type,
			full_name,
			country,
			kyc_status
		) VALUES ($1, 'RETAIL', $2, 'RO', 'VERIFIED')
	`, customerID, name)
	if err != nil {
		t.Fatalf("failed to insert test customer: %v", err)
	}

	_, err = s.Pool.Exec(context.Background(), `
		INSERT INTO bank.accounts (
			account_id,
			customer_id,
			iban,
			currency,
			account_type
		) VALUES ($1, $2, $3, 'EUR', 'CURRENT')
	`, accountID, customerID, iban)
	if err != nil {
		t.Fatalf("failed to insert test account: %v", err)
	}

	return customerID, accountID
}

func (s *Service) insertTransaction(t *testing.T, accountID pgtype.UUID, payerIban string, num int) {
	t.Helper()

	for i := 0; i < num; i++ {
		_, err := s.Pool.Exec(context.Background(), `
			INSERT INTO bank.transactions (
				account_id,
				booking_date,
				value_date,
				direction,
				amount_minor,
				currency,
				balance_after_minor,
				scheme,
				counterparty_name,
				counterparty_iban
			) VALUES (
				$1, CURRENT_DATE, CURRENT_DATE, 'CREDIT', 1000, 'EUR', $2,
				'SEPA_CT', 'Test Payer', $3
			)
		`, accountID, int64((i+1)*1000), payerIban)
		if err != nil {
			t.Fatalf("failed to insert test transaction: %v", err)
		}
	}
}
