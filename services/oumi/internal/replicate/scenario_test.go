package replicate

import (
	"encoding/json"
	dbhelper "pkg/db_helper"
	"testing"
)

func TestDeformedData(t *testing.T) {
	test := []struct {
		Name           string
		ExpectedOutput IncomingPayment
	}{
		{
			Name: "returns default payment with empty payee IBAN",
			ExpectedOutput: IncomingPayment{
				IntentID:             "7f3a9c2e-1b4d-4e6a-9c8f-2d5b6a1e0f43",
				TenantID:             "12345",
				Amount:               "125.50",
				Currency:             "EUR",
				PayerIban:            "IT53B872179390683191GCNOA8IO8NRL",
				PayeeIban:            "",
				PayeeName:            "John Doe",
				Segment:              "RETAIL",
				RemittanceInfo:       "Invoice 08/12/2008",
				PayeeVerification:    "MATCH",
				ActivePhoneCall:      false,
				RemoteAccessDetected: false,
			},
		},
	}

	for _, tt := range test {
		t.Run(tt.Name, func(t *testing.T) {
			payload, err := NewReplicate(nil).DeformedData()
			if err != nil {
				t.Fatalf("expected no error, got %v", err)
			}

			var got IncomingPayment
			if err := json.Unmarshal(payload, &got); err != nil {
				t.Fatalf("failed to unmarshal payload: %v", err)
			}
			if got != tt.ExpectedOutput {
				t.Fatalf("expected %+v, got %+v", tt.ExpectedOutput, got)
			}
		})
	}
}

func TestBlacklistWithoutDependencies(t *testing.T) {
	test := []struct {
		Name          string
		Service       *dbhelper.Service
		ExpectedError string
	}{
		{
			Name:          "fails when service is nil",
			Service:       nil,
			ExpectedError: "service, database pool, and redis client are required",
		},
		{
			Name:          "fails when service dependencies are missing",
			Service:       &dbhelper.Service{},
			ExpectedError: "service, database pool, and redis client are required",
		},
	}

	for _, tt := range test {
		t.Run(tt.Name, func(t *testing.T) {
			payload, err := NewReplicate(tt.Service).Blacklist()
			if err == nil {
				t.Fatalf("expected error %q, got payload %s", tt.ExpectedError, payload)
			}
			if err.Error() != tt.ExpectedError {
				t.Fatalf("expected error %q, got %q", tt.ExpectedError, err)
			}
		})
	}
}

func TestInsertTransactionValidation(t *testing.T) {
	test := []struct {
		Name            string
		AmountMinor     int64
		Count           int
		Direction       dbhelper.Direction
		ExpectedFailure bool
		ExpectedError   string
	}{
		{
			Name:            "rejects non-positive amount",
			AmountMinor:     0,
			Count:           1,
			Direction:       dbhelper.DirectionCredit,
			ExpectedFailure: true,
			ExpectedError:   "transaction amount must be positive",
		},
		{
			Name:            "rejects non-positive count",
			AmountMinor:     100,
			Count:           0,
			Direction:       dbhelper.DirectionCredit,
			ExpectedFailure: true,
			ExpectedError:   "transaction count must be positive",
		},
		{
			Name:            "rejects unsupported direction",
			AmountMinor:     100,
			Count:           1,
			Direction:       "UNKNOWN",
			ExpectedFailure: true,
			ExpectedError:   `unsupported transaction direction "UNKNOWN"`,
		},
	}

	for _, tt := range test {
		t.Run(tt.Name, func(t *testing.T) {
			s := &dbhelper.Service{}
			err := s.InsertTransaction(tt.AmountMinor, tt.Count, tt.Direction, false, false)
			if tt.ExpectedFailure {
				if err == nil {
					t.Fatal("expected an error, got nil")
				}
				if err.Error() != tt.ExpectedError {
					t.Fatalf("expected error %q, got %q", tt.ExpectedError, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("expected no error, got %v", err)
			}
		})
	}
}
