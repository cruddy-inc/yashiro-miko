package grpc

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"strings"
	"testing"

	"pkg/testenv"
	mikov1 "tsubaki/internal/gen/miko/v1"

	"github.com/google/uuid"
	"google.golang.org/protobuf/proto"
)

func TestRiskContext(t *testing.T) {
	env, err := testenv.NewEnv()
	if err != nil {
		t.Fatalf("failed to create test environment: %v", err)
	}
	t.Cleanup(func() {
		if err := env.Close(); err != nil {
			t.Errorf("failed to close test environment: %v", err)
		}
	})

	secretKey := make([]byte, 32)
	if _, err := rand.Read(secretKey); err != nil {
		t.Fatalf("failed to generate secret key: %v", err)
	}
	secretKeyHex := hex.EncodeToString(secretKey)

	service := NewService(env.Pool, secretKeyHex)
	payeeIban := "RO00" + strings.ToUpper(strings.ReplaceAll(uuid.NewString(), "-", "")[:16])
	payerIban := "RO00" + strings.ToUpper(strings.ReplaceAll(uuid.NewString(), "-", "")[:16])

	payeeCustomerID, payeeAccountID := service.insertCustomerAndAccount(t, "Test Payee", payeeIban)
	payerCustomerID, _ := service.insertCustomerAndAccount(t, "Test Payer", payerIban)
	service.insertTransaction(t, payeeAccountID, payerIban, 2)

	_, err = env.Pool.Exec(context.Background(), `
		INSERT INTO bank.devices (customer_id, device_id, platform, is_trusted)
		VALUES
			($1, 'shared-device', 'IOS', FALSE),
			($2, 'shared-device', 'IOS', TRUE)
	`, payeeCustomerID, payerCustomerID)
	if err != nil {
		t.Fatalf("failed to insert test devices: %v", err)
	}

	_, err = env.Pool.Exec(context.Background(), `
		INSERT INTO bank.sessions (
			customer_id, device_id, channel, ip, ip_country, is_proxy
		) VALUES
			($1, 'shared-device', 'MOBILE_APP', '192.0.2.10', 'DE', FALSE),
			($2, 'shared-device', 'MOBILE_APP', '192.0.2.10', 'DE', TRUE)
	`, payeeCustomerID, payerCustomerID)
	if err != nil {
		t.Fatalf("failed to insert test sessions: %v", err)
	}

	_, err = env.Pool.Exec(context.Background(), `
		INSERT INTO bank.profile_changes (customer_id, field)
		VALUES ($1, 'PHONE'), ($1, 'EMAIL')
	`, payerCustomerID)
	if err != nil {
		t.Fatalf("failed to insert test profile changes: %v", err)
	}

	_, err = env.Pool.Exec(context.Background(), `
		INSERT INTO bank.auth_events (customer_id, event_type)
		VALUES
			($1, 'LOGIN_FAILED'),
			($1, 'MFA_FAILED'),
			($1, 'PASSWORD_RESET')
	`, payerCustomerID)
	if err != nil {
		t.Fatalf("failed to insert test auth events: %v", err)
	}

	validPayload := &mikov1.GetRiskContextRequest{
		PayeeHashedIban: service.GetPayloadIban(t, payeeIban),
		PayerHashedIban: service.GetPayloadIban(t, payerIban),
	}
	missingPayeePayload := &mikov1.GetRiskContextRequest{
		PayerHashedIban: validPayload.PayerHashedIban,
	}
	missingPayerPayload := &mikov1.GetRiskContextRequest{
		PayeeHashedIban: validPayload.PayeeHashedIban,
	}
	invalidPayeePayload := &mikov1.GetRiskContextRequest{
		PayeeHashedIban: "invalid!",
		PayerHashedIban: validPayload.PayerHashedIban,
	}
	invalidPayerPayload := &mikov1.GetRiskContextRequest{
		PayeeHashedIban: validPayload.PayeeHashedIban,
		PayerHashedIban: "invalid!",
	}
	unknownPayerIban := "RO00" + strings.ToUpper(strings.ReplaceAll(uuid.NewString(), "-", "")[:16])
	service.insertCustomerAndAccount(t, "Unrelated Payer", unknownPayerIban)
	unknownPayerPayload := &mikov1.GetRiskContextRequest{
		PayeeHashedIban: validPayload.PayeeHashedIban,
		PayerHashedIban: service.GetPayloadIban(t, unknownPayerIban),
	}

	validResponse := &mikov1.FraudEnrichmentContextResponse{
		PayeeProfile: &mikov1.PayeeProfile{
			PayeeIdentifierHash:          validPayload.PayeeHashedIban,
			AccountAgeDays:               0,
			UniqueInboundSenders_24H:     1,
			TotalInboundVolume_24HMinor:  2000,
			OutboundToInboundRatio_24H:   0,
			UniqueOutboundRecipients_24H: 0,
			TotalOutboundVolume_24HMinor: 0,
		},
		PayerSecurity: &mikov1.PayerSecurityContext{
			IsTrustedDevice:        true,
			IsProxySession:         true,
			IpCountryMismatch:      true,
			PhoneChangedLast_72H:   true,
			EmailChangedLast_72H:   true,
			FailedAuthAttempts_24H: 2,
			PasswordResetLast_24H:  true,
		},
		PayeeNeighborhood: &mikov1.PayeeNeighborhood{
			CounterpartySummary: &mikov1.CounterpartySummary{
				TotalVolumeTransferredMinor: 2000,
				TransactionCount:            2,
			},
			SharesDeviceWithPayer:   true,
			SharesIpSubnetWithPayer: true,
		},
	}
	unknownPayerResponse := &mikov1.FraudEnrichmentContextResponse{
		PayeeProfile:  validResponse.PayeeProfile,
		PayerSecurity: &mikov1.PayerSecurityContext{},
		PayeeNeighborhood: &mikov1.PayeeNeighborhood{
			CounterpartySummary:     validResponse.PayeeNeighborhood.CounterpartySummary,
			SharesDeviceWithPayer:   false,
			SharesIpSubnetWithPayer: false,
		},
	}

	test := []struct {
		Name             string
		ExpectedFailure  bool
		Payload          *mikov1.GetRiskContextRequest
		ExpectedResponse *mikov1.FraudEnrichmentContextResponse
	}{
		{
			Name:             "valid payload returns risk context",
			Payload:          validPayload,
			ExpectedResponse: validResponse,
		},
		{
			Name:            "missing IBAN is rejected",
			ExpectedFailure: true,
			Payload:         missingPayeePayload,
		},
		{
			Name:            "invalid payload is rejected",
			ExpectedFailure: true,
			Payload:         missingPayerPayload,
		},
		{
			Name:            "invalid payee payload is rejected",
			ExpectedFailure: true,
			Payload:         invalidPayeePayload,
		},
		{
			Name:            "invalid payer payload is rejected",
			ExpectedFailure: true,
			Payload:         invalidPayerPayload,
		},
		{
			Name:             "payer without neighborhood matches",
			Payload:          unknownPayerPayload,
			ExpectedResponse: unknownPayerResponse,
		},
	}

	for _, tt := range test {
		t.Run(tt.Name, func(t *testing.T) {
			response, err := service.do(t, tt.Payload)
			if tt.ExpectedFailure && err == nil {
				t.Fatal("expected failure but got success")
			}
			if !tt.ExpectedFailure && err != nil {
				t.Fatalf("expected success but got failure: %v", err)
			}
			if tt.ExpectedResponse != nil && !proto.Equal(tt.ExpectedResponse, response) {
				t.Fatalf("unexpected risk context: got %+v, want %+v", response, tt.ExpectedResponse)
			}
		})
	}
}
