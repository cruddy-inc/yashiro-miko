package httpy

import (
	"bytes"
	"context"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"pkg/crypto"
	"testing"
	"time"
	"yaotose/internal/normalize"

	"github.com/bytedance/sonic"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
	"github.com/twmb/franz-go/pkg/kgo"
)

type Service struct {
	router http.Handler
	Redis  *redis.Client
	Kafka  *kgo.Client
	Pool   *pgxpool.Pool
}

func NewService(router http.Handler, redis *redis.Client, kafka *kgo.Client, pool *pgxpool.Pool) *Service {
	return &Service{
		router: router,
		Redis:  redis,
		Kafka:  kafka,
		Pool:   pool,
	}
}

func (s *Service) NormalizeToIban(payerIban string, payeeIban string) (payerNormalized string, payeeNormalized string) {
	payerNormalized, _ = normalize.NormalizeIBAN(payerIban)
	payeeNormalized, _ = normalize.NormalizeIBAN(payeeIban)

	return payerNormalized, payeeNormalized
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

// Provided payeeToken MUST be 64 character long
func (s *Service) insertPayerPayee(t *testing.T, payerNormIban string, payeeNormIban string, maxAmountEurMinor int64, postgres int, redis int) {
	t.Helper()

	ctx := context.Background()

	secret := "7c8f2b4a1e9d3c5b8f0a2d4e6f1b3c5a7e9d1b3c5a7e9d1b3c5a7e9d1b3c5a7e"
	secretKey, err := hex.DecodeString(secret)
	if err != nil {
		t.Fatalf("failed to decode secret key: %v", err)
	}

	payerToken := crypto.HMAC(secretKey, payerNormIban)
	payeeToken := crypto.HMAC(secretKey, payeeNormIban)

	switch {
	case postgres != 0:
		for i := 0; i < postgres; i++ {
			var currentAmount int64
			switch i % 3 {
			case 0:
				currentAmount = maxAmountEurMinor / 4
			case 1:
				currentAmount = maxAmountEurMinor / 2
			default:
				currentAmount = maxAmountEurMinor
			}

			// add an hour per each transaction (iteration, huhuh)
			addTime := int64(i * 3600)

			_, err := s.Pool.Exec(ctx, `
				INSERT INTO yaotose.payer_payee (
					tenant_id,
					payer_hash,
					payee_hash,
					total_amount,
					min_amount,
					max_amount,
					first_transaction,
					last_transaction
				) VALUES (
					'12345',
					$1, 
					$2, 
					$3, -- total_amount (of this transaction)
					$4, -- min_amount (of this transaction)
					$5, -- max_amount (of this transaction)
					EXTRACT(EPOCH FROM now())::bigint + $6, -- first_transaction
					EXTRACT(EPOCH FROM now())::bigint + $7  -- last_transaction
				) 
				ON CONFLICT (tenant_id, payer_hash, payee_hash) 
				DO UPDATE SET 
					n_payments = payer_payee.n_payments + 1, 
					total_amount = payer_payee.total_amount + EXCLUDED.total_amount, 
					min_amount = LEAST(payer_payee.min_amount, EXCLUDED.min_amount), 
					max_amount = GREATEST(payer_payee.max_amount, EXCLUDED.max_amount), 
					last_transaction = EXCLUDED.last_transaction; -- Uses the advanced time from EXCLUDED`,
				payerToken, payeeToken, currentAmount, currentAmount, currentAmount, addTime, addTime)
			if err != nil {
				t.Fatalf("failed to insert payer to payee transaction: %v", err)
			}
		}
	case redis != 0:
		for i := 0; i < redis; i++ {
			var currentAmount int64
			switch i % 3 {
			case 0:
				currentAmount = maxAmountEurMinor / 4
			case 1:
				currentAmount = maxAmountEurMinor / 2
			default:
				currentAmount = maxAmountEurMinor
			}

			pipe := s.Redis.TxPipeline()

			key := fmt.Sprintf("yaotose:%s:%s:%s:last20", "12345", payerToken, payeeToken)
			push := fmt.Sprintf("%d:%d", time.Now().Unix(), currentAmount)
			pipe.LPush(ctx, key, push)
			pipe.LTrim(ctx, key, 0, 19)
			pipe.Expire(ctx, key, 24*time.Hour+(time.Duration(i)*time.Hour))
			_, err := pipe.Exec(ctx)
			if err != nil {
				t.Fatalf("failed to insert redis transactions")
			}
		}
	}
}

// Provided payeeToken MUST be 64 character long
func (s *Service) insertBlacklist(t *testing.T, payeeNormIban string, redis bool) {
	t.Helper()

	secret := "7c8f2b4a1e9d3c5b8f0a2d4e6f1b3c5a7e9d1b3c5a7e9d1b3c5a7e9d1b3c5a7e"
	secretKey, err := hex.DecodeString(secret)
	if err != nil {
		t.Fatalf("failed to decode secret key: %v", err)
	}

	payeeToken := crypto.HMAC(secretKey, payeeNormIban)

	if redis {
		_, err := s.Redis.Set(context.Background(), "yaotose:payee:blacklist:"+payeeToken, 1, 24*time.Hour).Result()
		if err != nil {
			t.Fatalf("failed to insert blacklisted user: %v", err)
		}
	}

	_, err = s.Pool.Exec(context.Background(), `
		INSERT INTO yaotose.blacklist (
			tenant_id,
			iban_hash,
			ai_message,
			expires_at
		) VALUES (
			$1,
			$2,
			'GYAHAHAHA, IT IS A TEST',
			now() + interval '24 hours'
		) ON CONFLICT (tenant_id, iban_hash) DO UPDATE SET 
			ai_message = EXCLUDED.ai_message,
			expires_at = GREATEST(COALESCE(blacklist.expires_at, now()), now() + interval '24 hours');
	`, "12345", payeeToken)
	if err != nil {
		t.Fatalf("failed to insert blacklisted user: %v", err)
	}
}
