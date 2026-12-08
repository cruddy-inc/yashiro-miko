package replicate

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"pkg/crypto"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
	"github.com/twmb/franz-go/pkg/kgo"
)

type Payer struct {
	PayerRawIban    string
	PayerToken      string
	PayerGCM        string
	PayerCustomerId pgtype.UUID
	PayerAccountId  pgtype.UUID
	PayerDeviceId   string
	PayerSessionId  string
}

type Payee struct {
	PayeeRawIban      string
	PayeeToken        string
	PayeeGCM          string
	PayeeCustomerId   pgtype.UUID
	PayeeAccountId    pgtype.UUID
	PayeeDeviceId     string
	PayeeSessionId    string
	BalanceAfterMinor int64
}

type Service struct {
	Pool  *pgxpool.Pool
	Redis *redis.Client
	Kafka *kgo.Client
	Payer *Payer
	Payee *Payee
}

func NewService(
	pool *pgxpool.Pool,
	redis *redis.Client,
	kafka *kgo.Client,
	payer *Payer,
	payee *Payee,

) *Service {
	return &Service{
		Pool:  pool,
		Redis: redis,
		Kafka: kafka,
		Payer: payer,
		Payee: payee,
	}
}

type CryptoService struct {
	RawIban   string
	SecretKey string
}

func NewServiceCrypto(iban string, secretKey string) *CryptoService {
	return &CryptoService{
		RawIban:   iban,
		SecretKey: secretKey,
	}
}

func SecretGenerator() string {
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	secretKey := hex.EncodeToString(b)
	return secretKey
}

func (c *CryptoService) HMAC() string {
	secret, _ := hex.DecodeString(c.SecretKey)

	return crypto.HMAC(secret, c.RawIban)
}

func (c *CryptoService) aesEnc() string {
	secret, _ := hex.DecodeString(c.SecretKey)
	iban, _ := crypto.EncryptVaultIban(secret, c.RawIban)
	return string(iban)
}

func (s *Service) insertCustomer(countryMismatch bool) (payerCustomerId *pgtype.UUID, payeeCustomerId *pgtype.UUID) {
	sqlString := `
		INSERT INTO bank.customers(
			customer_type,
			full_name,
			country,
			kyc_status
		) VALUES (
			'RETAIL',
			'Shiori Oumi',
			$1,
			'PENDING'
		) RETURNING customer_id;
	`

	err := s.Pool.QueryRow(context.Background(), sqlString, "IT").Scan(&payerCustomerId)
	if err != nil {
		fmt.Fprintf(os.Stdout, "helper: failed to insert payer customer data: %v", err)
		return nil, nil
	}

	payeeCountry := "IT"
	if countryMismatch {
		payeeCountry = "US"
	}

	err = s.Pool.QueryRow(context.Background(), sqlString, payeeCountry).Scan(&payeeCustomerId)
	if err != nil {
		fmt.Fprintf(os.Stdout, "helper: failed to insert payee customer data: %v", err)
		return nil, nil
	}

	return payerCustomerId, payeeCustomerId
}

func (s *Service) insertAccounts(availableBalanceMinor int64) (payerAccountId *pgtype.UUID, payeeAccountId *pgtype.UUID) {
	sqlString := `
		INSERT INTO bank.accounts(
			customer_id,
			iban,
			currency,
			account_type,
			available_balance_minor
		) VALUES (
			$1,
			$2,
			'EUR',
			'CURRENT',
			$3 
		) RETURNING account_id;
	`

	err := s.Pool.QueryRow(context.Background(), sqlString, s.Payer.PayerCustomerId, s.Payer.PayerRawIban, availableBalanceMinor).Scan(&payerAccountId)
	if err != nil {
		fmt.Fprintf(os.Stdout, "failed to insert payer account")
		return nil, nil
	}

	err = s.Pool.QueryRow(context.Background(), sqlString, s.Payee.PayeeCustomerId, s.Payee.PayeeRawIban, availableBalanceMinor).Scan(&payeeAccountId)
	if err != nil {
		fmt.Fprintf(os.Stdout, "failed to insert payee account")
		return nil, nil
	}

	s.Payee.BalanceAfterMinor = availableBalanceMinor

	return payerAccountId, payeeAccountId
}

func (s *Service) insertDevices(deviceId string, sharesDevice bool) (PayerDeviceId string, PayeeDeviceId string) {
	sqlString := `
		INSERT INTO bank.devices(
			customer_id,
			device_id,
			platform
		) VALUES (
			$1,
			$2,
			'ANDROID' 
		);
	`

	payeeDeviceId := deviceId
	if sharesDevice {
		payeeDeviceId = deviceId + "_super_cute_fish"
	}

	err := s.Pool.QueryRow(context.Background(), sqlString, s.Payer.PayerCustomerId, deviceId).Scan(&PayerDeviceId)
	if err != nil {
		fmt.Fprintf(os.Stdout, "failed to insert payer device: %v", err)
		return
	}

	err = s.Pool.QueryRow(context.Background(), sqlString, s.Payee.PayeeCustomerId, payeeDeviceId).Scan(&PayeeDeviceId)
	if err != nil {
		fmt.Fprintf(os.Stdout, "failed to insert payee device: %v", err)
		return
	}

	return PayerDeviceId, PayeeDeviceId
}

type Method string

const (
	MethodPin       Method = "PIN"
	MethodBiometric Method = "BIOMETRIC"
	MethodPassword  Method = "PASSWORD_2FA"
)

func (s *Service) insertSessions(isProxy bool, mismatchCountry bool, authMethod Method) (PayerSessionId string, PayeeSessionId string) {
	sqlString := `
		INSERT INTO bank.sessions(
			customer_id,
			device_id,
			channel,
			ip_country,
			ip_proxy,
			auth_method
		) VALUES (
			$1,
			$2,
			'MOBILE_APP',
			$3,
			$4,
			$5
		) RETURNING session_id;
	`

	payeeCountry := "IT"
	if mismatchCountry {
		payeeCountry = "US"
	}

	err := s.Pool.QueryRow(context.Background(), sqlString, s.Payer.PayerCustomerId, s.Payer.PayerDeviceId, "IT", false, authMethod).Scan(&PayerSessionId)
	if err != nil {
		fmt.Fprintf(os.Stdout, "failed to insert payer session: %v", err)
		return
	}

	err = s.Pool.QueryRow(context.Background(), sqlString, s.Payee.PayeeCustomerId, s.Payee.PayeeDeviceId, payeeCountry, isProxy, authMethod).Scan(&PayeeSessionId)
	if err != nil {
		fmt.Fprintf(os.Stdout, "failed to insert payee session: %v", err)
		return
	}

	return PayerSessionId, PayeeSessionId
}

func (s *Service) insertAuthEvents(payeeAsPayer bool, failedAttempts int, passwordReset bool) {
	payerDeviceId := s.Payer.PayerDeviceId
	if payeeAsPayer {
		payerDeviceId = s.Payee.PayeeDeviceId
	}

	event := "LOGIN_FAILED"
	if passwordReset && failedAttempts == 0 {
		failedAttempts = 1
		event = "PASSWORD_RESET"
	}

	for i := 0; i < failedAttempts; i++ {
		if i == 1 {
			event = "LOGIN_FAILED"
		}

		_, err := s.Pool.Exec(context.Background(), `
		INSERT INTO bank.auth_events(
			customer_id,
			device_id,
			event_type
		) VALUES (
			$1,
			$2,
			$3
		);`, s.Payer.PayerCustomerId, payerDeviceId, event)
		if err != nil {
			fmt.Fprintf(os.Stdout, "failed to insert auth event: %v", err)
			return
		}
	}
}

func (s *Service) insertProfileChanges(emailChanged bool, phoneChanged bool) {
	sqlString := `
		INSERT INTO bank.profile_changes(
			customer_id,
			field
		) VALUES (
			$1,
			$2
		);
	`

	if emailChanged {
		_, err := s.Pool.Exec(context.Background(), sqlString, s.Payer.PayerCustomerId, "EMAIL")
		if err != nil {
			fmt.Fprintf(os.Stdout, "failed to insert profile change: %v", err)
			return
		}
	}
	if phoneChanged {
		_, err := s.Pool.Exec(context.Background(), sqlString, s.Payer.PayerCustomerId, "PHONE")
		if err != nil {
			fmt.Fprintf(os.Stdout, "failed to insert profile change: %v", err)
			return
		}
	}
}

type Direction string

const (
	DirectionCredit Direction = "CREDIT"
	DirectionDebit  Direction = "DEBIT"
)

// payerPayee overrides sameCounterparty if both are true
func (s *Service) insertTransaction(amountMinor int64, count int, direction Direction, sameCounterparty bool, payerPayee bool) (ammountMinor int64, err error) {
	if amountMinor <= 0 {
		return 0, fmt.Errorf("transaction amount must be positive")
	}
	if count <= 0 {
		return 0, fmt.Errorf("transaction count must be positive")
	}
	if direction != DirectionCredit && direction != DirectionDebit {
		return 0, fmt.Errorf("unsupported transaction direction %q", direction)
	}

	ctx := context.Background()
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return 0, fmt.Errorf("begin transaction batch: %w", err)
	}
	defer tx.Rollback(ctx)

	balance := s.Payee.BalanceAfterMinor
	redisPipe := s.Redis.TxPipeline()

	var counterparty string
	if sameCounterparty {
		counterparty, err = randomCounterpartyIBAN()
		if err != nil {
			return 0, fmt.Errorf("generate counterparty IBAN: %w", err)
		}
	}
	if payerPayee {
		counterparty = s.Payer.PayerRawIban
	}

	for i := 0; i < count; i++ {
		if !sameCounterparty {
			for {
				counterparty, err = randomCounterpartyIBAN()
				if err != nil {
					return 0, fmt.Errorf("generate counterparty IBAN: %w", err)
				}
			}
		}

		switch direction {
		case DirectionCredit:
			balance += amountMinor
		case DirectionDebit:
			balance -= amountMinor
		}

		_, err = tx.Exec(ctx, `
		INSERT INTO bank.transactions(
			account_id,
			booking_date,
			value_date,
			direction,
			amount_minor,
			currency,
			balance_after_minor,
			scheme,
			counterparty_iban
		) VALUES (
			$1,
			CURRENT_DATE,
			CURRENT_DATE,
			$2,
			$3,
			'EUR',
			$4,
			'SEPA_CT',
			$5
		)
	`, s.Payee.PayeeAccountId, direction, amountMinor, balance, counterparty)
		if err != nil {
			return 0, fmt.Errorf("insert transaction %d: %w", i+1, err)
		}

		if payerPayee {
			payerHash, payeeHash := s.Payer.PayerToken, s.Payee.PayeeToken
			if direction == DirectionDebit {
				payerHash, payeeHash = s.Payee.PayeeToken, counterparty
			}
			occurredAt := time.Now().Unix()

			_, err = tx.Exec(ctx, `
			INSERT INTO yaotose.payer_payee (
				tenant_id,
				payer_hash,
				payee_hash,
				total_amount,
				min_amount,
				max_amount,
				first_transaction,
				last_transaction
			) VALUES ("12345", $2, $3, $4, $4, $4, $5, $5)
			ON CONFLICT (tenant_id, payer_hash, payee_hash) DO UPDATE SET
				n_payments = payer_payee.n_payments + 1,
				total_amount = payer_payee.total_amount + EXCLUDED.total_amount,
				min_amount = LEAST(payer_payee.min_amount, EXCLUDED.min_amount),
				max_amount = GREATEST(payer_payee.max_amount, EXCLUDED.max_amount),
				first_transaction = LEAST(payer_payee.first_transaction, EXCLUDED.first_transaction),
				last_transaction = GREATEST(payer_payee.last_transaction, EXCLUDED.last_transaction)
		`, payerHash, payeeHash, amountMinor, occurredAt)
			if err != nil {
				return 0, fmt.Errorf("insert Yaotose payer-payee history %d: %w", i+1, err)
			}

			key := fmt.Sprintf("yaotose:12345:%s:%s:last20", payerHash, payeeHash)
			redisPipe.LPush(ctx, key, fmt.Sprintf("%d:%d", occurredAt, amountMinor))
			redisPipe.LTrim(ctx, key, 0, 19)
			redisPipe.Expire(ctx, key, 24*time.Hour)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return 0, fmt.Errorf("commit transaction batch: %w", err)
	}

	if _, err := redisPipe.Exec(ctx); err != nil {
		return 0, fmt.Errorf("insert Yaotose Redis history: %w", err)
	}

	return balance, nil
}

func (s *Service) insertBlacklist(message string) error {
	if s == nil || s.Pool == nil || s.Redis == nil {
		return fmt.Errorf("service, database pool, and redis client are required")
	}

	ctx := context.Background()
	_, err := s.Pool.Exec(ctx, `
		INSERT INTO yaotose.blacklist (
			tenant_id,
			iban_hash,
			ai_message,
			expires_at
		) VALUES ("12345", $2, $3, $4)
		ON CONFLICT (tenant_id, iban_hash) DO UPDATE SET
			ai_message = EXCLUDED.ai_message,
			expires_at = GREATEST(
				COALESCE(blacklist.expires_at, now()),
				EXCLUDED.expires_at
			)
	`, s.Payee.PayeeToken, message, time.Now().Add(24*time.Hour))
	if err != nil {
		return fmt.Errorf("insert Yaotose Postgres blacklist entry: %w", err)
	}
	if _, err := s.Redis.Set(ctx, "yaotose:payee:blacklist:"+s.Payee.PayeeToken, 1, 24*time.Hour).Result(); err != nil {
		return fmt.Errorf("insert Yaotose Redis blacklist entry: %w", err)
	}
	return nil
}

func randomCounterpartyIBAN() (string, error) {
	const alphabet = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZ"
	random := make([]byte, 25)
	if _, err := rand.Read(random); err != nil {
		return "", err
	}
	for i := range random {
		if i < 2 {
			random[i] = '0' + random[i]%10
		} else {
			random[i] = alphabet[int(random[i])%len(alphabet)]
		}
	}
	return "IT" + string(random), nil
}
