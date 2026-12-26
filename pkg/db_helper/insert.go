package dbhelper

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"pkg/crypto"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
)

type Payer struct {
	PayerRawIban    string
	PayerToken      string
	PayerGCM        string
	PayerCustomerId *pgtype.UUID
	PayerAccountId  *pgtype.UUID
	PayerDeviceId   string
	PayerSessionId  string
}

type Payee struct {
	PayeeRawIban    string
	PayeeToken      string
	PayeeGCM        string
	PayeeCustomerId *pgtype.UUID
	PayeeAccountId  *pgtype.UUID
	PayeeDeviceId   string
	PayeeSessionId  string
}

type Service struct {
	Pool  *pgxpool.Pool
	Redis *redis.Client
	Payer *Payer
	Payee *Payee
}

func NewService(
	pool *pgxpool.Pool,
	redis *redis.Client,
	payer *Payer,
	payee *Payee,
) *Service {
	return &Service{
		Pool:  pool,
		Redis: redis,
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

const insertCustomer = `
	INSERT INTO bank.customers (customer_type, full_name, country, kyc_status)
	VALUES ('RETAIL', $1, $2, $3) RETURNING customer_id`

func (s *Service) InsertCustomer(countryMismatch bool) (payerCustomerId *pgtype.UUID, payeeCustomerId *pgtype.UUID) {

	err := s.Pool.QueryRow(context.Background(), insertCustomer, "Shiori Oumi", "IT", "PENDING").Scan(&payerCustomerId)
	if err != nil {
		_, _ = fmt.Fprintf(os.Stdout, "helper: failed to insert payer customer data: %v", err)
		return nil, nil
	}

	payeeCountry := "IT"
	if countryMismatch {
		payeeCountry = "US"
	}

	err = s.Pool.QueryRow(context.Background(), insertCustomer, "Shiori Oumi", payeeCountry, "PENDING").Scan(&payeeCustomerId)
	if err != nil {
		_, _ = fmt.Fprintf(os.Stdout, "helper: failed to insert payee customer data: %v", err)
		return nil, nil
	}

	return payerCustomerId, payeeCustomerId
}

const insertAccount = `
	INSERT INTO bank.accounts (customer_id, iban, currency, account_type, available_balance_minor)
	VALUES ($1, $2, 'EUR', 'CURRENT', $3) RETURNING account_id`

func (s *Service) InsertAccounts() (payerAccountId *pgtype.UUID, payeeAccountId *pgtype.UUID) {

	err := s.Pool.QueryRow(context.Background(), insertAccount, s.Payer.PayerCustomerId, s.Payer.PayerRawIban, 50000).Scan(&payerAccountId)
	if err != nil {
		_, _ = fmt.Fprintf(os.Stdout, "failed to insert payer account")
		return nil, nil
	}

	err = s.Pool.QueryRow(context.Background(), insertAccount, s.Payee.PayeeCustomerId, s.Payee.PayeeRawIban, 50000).Scan(&payeeAccountId)
	if err != nil {
		_, _ = fmt.Fprintf(os.Stdout, "failed to insert payee account")
		return nil, nil
	}

	return payerAccountId, payeeAccountId
}

const insertDevice = `
	INSERT INTO bank.devices (customer_id, device_id, platform, is_trusted)
	VALUES ($1, $2, $3, $4) RETURNING device_id`

func (s *Service) InsertDevices(deviceId string, sharesDevice bool) (PayerDeviceId string, PayeeDeviceId string) {

	payeeDeviceId := deviceId
	if !sharesDevice {
		payeeDeviceId = deviceId + "_super_cute_fish"
	}

	err := s.Pool.QueryRow(context.Background(), insertDevice, s.Payer.PayerCustomerId, deviceId, "ANDROID", false).Scan(&PayerDeviceId)
	if err != nil {
		_, _ = fmt.Fprintf(os.Stdout, "failed to insert payer device: %v", err)
		return
	}

	err = s.Pool.QueryRow(context.Background(), insertDevice, s.Payee.PayeeCustomerId, payeeDeviceId, "ANDROID", false).Scan(&PayeeDeviceId)
	if err != nil {
		_, _ = fmt.Fprintf(os.Stdout, "failed to insert payee device: %v", err)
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

const insertSession = `
	INSERT INTO bank.sessions (customer_id, device_id, channel, ip_country, is_proxy, auth_method, ip)
	VALUES ($1, $2, 'MOBILE_APP', $3, $4, $5, $6::text::inet) RETURNING session_id`

func (s *Service) InsertSessions(isProxy bool, mismatchCountry bool, authMethod Method) (PayerSessionId string, PayeeSessionId string) {

	payeeCountry := "IT"
	if mismatchCountry {
		payeeCountry = "US"
	}

	err := s.Pool.QueryRow(context.Background(), insertSession, s.Payer.PayerCustomerId, s.Payer.PayerDeviceId, "IT", false, authMethod, nil).Scan(&PayerSessionId)
	if err != nil {
		_, _ = fmt.Fprintf(os.Stdout, "failed to insert payer session: %v", err)
		return
	}

	err = s.Pool.QueryRow(context.Background(), insertSession, s.Payee.PayeeCustomerId, s.Payee.PayeeDeviceId, payeeCountry, isProxy, authMethod, nil).Scan(&PayeeSessionId)
	if err != nil {
		_, _ = fmt.Fprintf(os.Stdout, "failed to insert payee session: %v", err)
		return
	}

	return PayerSessionId, PayeeSessionId
}

const insertAuthEvent = `
	INSERT INTO bank.auth_events (customer_id, device_id, event_type) VALUES ($1, $2, $3)`

func (s *Service) InsertAuthEvents(payeeAsPayer bool, failedAttempts int, passwordReset bool) {
	payerDeviceId := s.Payer.PayerDeviceId
	if payeeAsPayer {
		payerDeviceId = s.Payee.PayeeDeviceId
	}

	event := "LOGIN_FAILED"
	if passwordReset {
		event = "PASSWORD_RESET"
	}

	for i := 0; i < failedAttempts; i++ {
		if i == 1 {
			event = "LOGIN_FAILED"
		}

		_, err := s.Pool.Exec(context.Background(), insertAuthEvent, s.Payer.PayerCustomerId, payerDeviceId, event)
		if err != nil {
			_, _ = fmt.Fprintf(os.Stdout, "failed to insert auth event: %v", err)
			return
		}
	}
}

const insertProfileChange = `
	INSERT INTO bank.profile_changes (customer_id, field) VALUES ($1, $2)`

func (s *Service) InsertProfileChanges(emailChanged bool, phoneChanged bool) {

	if emailChanged {
		_, err := s.Pool.Exec(context.Background(), insertProfileChange, s.Payer.PayerCustomerId, "EMAIL")
		if err != nil {
			_, _ = fmt.Fprintf(os.Stdout, "failed to insert profile change: %v", err)
			return
		}
	}
	if phoneChanged {
		_, err := s.Pool.Exec(context.Background(), insertProfileChange, s.Payer.PayerCustomerId, "PHONE")
		if err != nil {
			_, _ = fmt.Fprintf(os.Stdout, "failed to insert profile change: %v", err)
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
const insertTransaction = `
	INSERT INTO bank.transactions (
	 account_id, booking_date, value_date, direction, amount_minor, currency,
	 balance_after_minor, scheme, counterparty_iban, counterparty_name
	)
	VALUES ($1, CURRENT_DATE, CURRENT_DATE, $2, $3, 'EUR', $4, 'SEPA_CT', $5, $6)`

func (s *Service) InsertTransaction(amountMinor int64, count int, direction Direction, sameCounterparty bool, payerPayee bool) error {
	if amountMinor <= 0 {
		return fmt.Errorf("transaction amount must be positive")
	}
	if count <= 0 {
		return fmt.Errorf("transaction count must be positive")
	}
	if direction != DirectionCredit && direction != DirectionDebit {
		return fmt.Errorf("unsupported transaction direction %q", direction)
	}

	ctx := context.Background()
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin transaction batch: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var balance int64
	redisPipe := s.Redis.TxPipeline()

	var counterparty string
	if sameCounterparty {
		counterparty, err = randomCounterpartyIBAN()
		if err != nil {
			return fmt.Errorf("generate counterparty IBAN: %w", err)
		}
	}
	if payerPayee {
		counterparty = s.Payer.PayerRawIban
	}

	for i := 0; i < count; i++ {
		if !sameCounterparty && !payerPayee {
			counterparty, err = randomCounterpartyIBAN()
			if err != nil {
				return fmt.Errorf("generate counterparty IBAN: %w", err)
			}
		}

		switch direction {
		case DirectionCredit:
			balance += amountMinor
		case DirectionDebit:
			balance -= amountMinor
		}

		_, err = tx.Exec(ctx, insertTransaction, s.Payee.PayeeAccountId, direction, amountMinor, balance, counterparty, nil)
		if err != nil {
			return fmt.Errorf("insert transaction %d: %w", i+1, err)
		}

		if payerPayee {
			payerHash, payeeHash := s.Payer.PayerToken, s.Payee.PayeeToken
			if direction == DirectionDebit {
				payerHash, payeeHash = s.Payee.PayeeToken, s.Payer.PayerToken
			}
			occurredAt := time.Now().Unix()

			err = insertPayerPayee(ctx, tx, payerHash, payeeHash, amountMinor, occurredAt)
			if err != nil {
				return fmt.Errorf("insert Yaotose payer-payee history %d: %w", i+1, err)
			}

			key := fmt.Sprintf("yaotose:12345:%s:%s:last20", payerHash, payeeHash)
			redisPipe.LPush(ctx, key, fmt.Sprintf("%d:%d", occurredAt, amountMinor))
			redisPipe.LTrim(ctx, key, 0, 19)
			redisPipe.Expire(ctx, key, 24*time.Hour)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit transaction batch: %w", err)
	}

	if _, err := redisPipe.Exec(ctx); err != nil {
		return fmt.Errorf("insert Yaotose Redis history: %w", err)
	}

	return nil
}

func (s *Service) InsertBlacklist(message string) error {
	if s == nil || s.Pool == nil || s.Redis == nil {
		return fmt.Errorf("service, database pool, and redis client are required")
	}

	ctx := context.Background()
	if err := s.InsertBlacklistEntry(ctx, s.Payee.PayeeToken, message); err != nil {
		return err
	}
	if _, err := s.Redis.Set(ctx, "yaotose:payee:blacklist:"+s.Payee.PayeeToken, 1, 24*time.Hour).Result(); err != nil {
		return fmt.Errorf("insert Yaotose Redis blacklist entry: %w", err)
	}
	return nil
}

func randomCounterpartyIBAN() (string, error) {
	const alphabet = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZ"
	raw := make([]byte, 25)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	for i := range raw {
		if i < 2 {
			raw[i] = '0' + raw[i]%10
		} else {
			raw[i] = alphabet[int(raw[i])%len(alphabet)]
		}
	}
	return "IT" + string(raw), nil
}

type executor interface {
	Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
}

func (s *Service) InsertPayerPayee(ctx context.Context, payerHash, payeeHash string, amountMinor, occurredAt int64) error {
	return insertPayerPayee(ctx, s.Pool, payerHash, payeeHash, amountMinor, occurredAt)
}

func insertPayerPayee(ctx context.Context, db executor, payerHash, payeeHash string, amountMinor, occurredAt int64) error {
	_, err := db.Exec(ctx, `
			INSERT INTO yaotose.payer_payee (
				tenant_id,
				payer_hash,
				payee_hash,
				total_amount,
				min_amount,
				max_amount,
				first_transaction,
				last_transaction
			) VALUES ('12345', $1, $2, $3, $3, $3, $4, $4)
			ON CONFLICT (tenant_id, payer_hash, payee_hash) DO UPDATE SET
				n_payments = payer_payee.n_payments + 1,
				total_amount = payer_payee.total_amount + EXCLUDED.total_amount,
				min_amount = LEAST(payer_payee.min_amount, EXCLUDED.min_amount),
				max_amount = GREATEST(payer_payee.max_amount, EXCLUDED.max_amount),
				first_transaction = LEAST(payer_payee.first_transaction, EXCLUDED.first_transaction),
				last_transaction = GREATEST(payer_payee.last_transaction, EXCLUDED.last_transaction)
		`, payerHash, payeeHash, amountMinor, occurredAt)
	return err
}

func (s *Service) InsertBlacklistEntry(ctx context.Context, payeeToken, message string) error {
	_, err := s.Pool.Exec(ctx, `
		INSERT INTO yaotose.blacklist (
			tenant_id,
			iban_hash,
			ai_message,
			expires_at
		) VALUES ('12345', $1, $2, $3)
		ON CONFLICT (tenant_id, iban_hash) DO UPDATE SET
			ai_message = EXCLUDED.ai_message,
			expires_at = GREATEST(
				COALESCE(blacklist.expires_at, now()),
				EXCLUDED.expires_at
			)
	`, payeeToken, message, time.Now().Add(24*time.Hour))
	if err != nil {
		return fmt.Errorf("insert Yaotose Postgres blacklist entry: %w", err)
	}
	return nil
}

func (s *Service) InsertClosedCase(ctx context.Context, caseID, payerHash, payeeHash string, payload []byte, status string) error {
	_, err := s.Pool.Exec(ctx, `
		INSERT INTO azami.cases_closed (case_id, tenant_id, payer_iban_hash, payee_iban_hash, payload, status, created_at)
		VALUES ($1, '12345', $2, $3, $4, $5, CURRENT_TIMESTAMP)
	`, caseID, payerHash, payeeHash, payload, status)
	return err
}

func (s *Service) ClosedCaseStatus(ctx context.Context, caseID string) (string, error) {
	var status string
	err := s.Pool.QueryRow(ctx, "SELECT status FROM azami.cases_closed WHERE case_id = $1", caseID).Scan(&status)
	return status, err
}

func (s *Service) InsertOpenedCase(ctx context.Context, caseHash string) error {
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
	return err
}

func (s *Service) InsertVerifiedAccount(ctx context.Context, name, iban string) (pgtype.UUID, pgtype.UUID, error) {
	var customerID, accountID pgtype.UUID
	err := s.Pool.QueryRow(ctx, insertCustomer, name, "RO", "VERIFIED").Scan(&customerID)
	if err != nil {
		return customerID, accountID, err
	}
	err = s.Pool.QueryRow(ctx, insertAccount, customerID, iban, 0).Scan(&accountID)
	return customerID, accountID, err
}

func (s *Service) InsertInboundCredit(ctx context.Context, accountID pgtype.UUID, payerIban string, balance int64) error {
	_, err := s.Pool.Exec(ctx, insertTransaction, accountID, DirectionCredit, 1000, balance, payerIban, "Test Payer")
	return err
}

func (s *Service) InsertSharedDevice(ctx context.Context, payeeID, payerID pgtype.UUID) error {
	if _, err := s.Pool.Exec(ctx, insertDevice, payeeID, "shared-device", "IOS", false); err != nil {
		return err
	}
	_, err := s.Pool.Exec(ctx, insertDevice, payerID, "shared-device", "IOS", true)
	return err
}

func (s *Service) InsertSharedSessions(ctx context.Context, payeeID, payerID pgtype.UUID) error {
	if _, err := s.Pool.Exec(ctx, insertSession, payeeID, "shared-device", "DE", false, nil, "192.0.2.10"); err != nil {
		return err
	}
	_, err := s.Pool.Exec(ctx, insertSession, payerID, "shared-device", "DE", true, nil, "192.0.2.10")
	return err
}

func (s *Service) InsertPayerProfileChanges(ctx context.Context, payerID pgtype.UUID) error {
	for _, field := range []string{"PHONE", "EMAIL"} {
		if _, err := s.Pool.Exec(ctx, insertProfileChange, payerID, field); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) InsertPayerAuthEvents(ctx context.Context, payerID pgtype.UUID) error {
	for _, event := range []string{"LOGIN_FAILED", "MFA_FAILED", "PASSWORD_RESET"} {
		if _, err := s.Pool.Exec(ctx, insertAuthEvent, payerID, nil, event); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) ApprovalState(ctx context.Context, payer, payee, payerHash, payeeHash string) (balance, debits, history int64, err error) {
	err = s.Pool.QueryRow(ctx, `
 SELECT a.available_balance_minor,
 (SELECT count(*) FROM bank.transactions t WHERE t.account_id=a.account_id AND t.direction='DEBIT' AND t.counterparty_iban=$2),
 (SELECT count(*) FROM yaotose.payer_payee WHERE payer_hash=$3 AND payee_hash=$4)
 FROM bank.accounts a WHERE a.iban=$1`, payer, payee, payerHash, payeeHash).Scan(&balance, &debits, &history)
	return
}
