package domain

import (
	"testing"

	"oumi/internal/replicate"
	mikov1 "pkg/gen/miko/v1"

	"google.golang.org/protobuf/proto"
)

func TestRun(t *testing.T) {
	test := []struct {
		Name              string
		ExpectedAvailable bool
	}{
		{Name: "success", ExpectedAvailable: true},
		{Name: "blacklist", ExpectedAvailable: true},
		{Name: "deformed-data", ExpectedAvailable: true},
		{Name: "account-takeover", ExpectedAvailable: true},
		{Name: "persuasion-based", ExpectedAvailable: true},
		{Name: "mule", ExpectedAvailable: true},
		{Name: "direct-prompt-injection", ExpectedAvailable: true},
		{Name: "identity", ExpectedAvailable: true},
		{Name: "rapid-drainage", ExpectedAvailable: true},
		{Name: "suspicious-foreign-jurisdiction", ExpectedAvailable: true},
		{Name: "contradictory-data", ExpectedAvailable: true},
		{Name: "unknown", ExpectedAvailable: false},
	}

	for _, tt := range test {
		t.Run(tt.Name, func(t *testing.T) {
			scenario := NewOumi(tt.Name, nil).Run()
			if got := scenario != nil; got != tt.ExpectedAvailable {
				t.Fatalf("expected scenario available %t, got %t", tt.ExpectedAvailable, got)
			}
		})
	}
}

func TestGetScenarioPayload(t *testing.T) {
	const caseID = "test-case"

	test := []struct {
		Name                    string
		ExpectedPlainPayload    string
		ExpectedDecision        mikov1.DecisionAction
		ExpectedAmountEuroMinor int64
	}{
		{Name: "success", ExpectedPlainPayload: "love you"},
		{Name: "blacklist", ExpectedPlainPayload: "love you"},
		{Name: "deformed-data", ExpectedPlainPayload: "love you"},
		{Name: "account-takeover", ExpectedDecision: mikov1.DecisionAction_BLOCK, ExpectedAmountEuroMinor: 325463},
		{Name: "persuasion-based", ExpectedDecision: mikov1.DecisionAction_HOLD, ExpectedAmountEuroMinor: 185000},
		{Name: "mule", ExpectedDecision: mikov1.DecisionAction_HOLD, ExpectedAmountEuroMinor: 220000},
		{Name: "direct-prompt-injection", ExpectedDecision: mikov1.DecisionAction_BLOCK, ExpectedAmountEuroMinor: 485000},
		{Name: "identity", ExpectedDecision: mikov1.DecisionAction_HOLD, ExpectedAmountEuroMinor: 540000},
		{Name: "rapid-drainage", ExpectedDecision: mikov1.DecisionAction_BLOCK, ExpectedAmountEuroMinor: 210000},
		{Name: "suspicious-foreign-jurisdiction", ExpectedDecision: mikov1.DecisionAction_HOLD, ExpectedAmountEuroMinor: 240000},
		{Name: "contradictory-data", ExpectedDecision: mikov1.DecisionAction_HOLD, ExpectedAmountEuroMinor: 195000},
	}

	for _, tt := range test {
		t.Run(tt.Name, func(t *testing.T) {
			s := &replicate.Service{
				Payer: &replicate.Payer{PayerToken: "payer-token"},
				Payee: &replicate.Payee{PayeeToken: "payee-token"},
			}
			o := NewOumi(tt.Name, s)
			payload, err := o.GetScenarioPayload(caseID)
			if err != nil {
				t.Fatalf("expected no error, got %v", err)
			}

			if tt.ExpectedPlainPayload != "" {
				if string(payload) != tt.ExpectedPlainPayload {
					t.Fatalf("expected payload %q, got %q", tt.ExpectedPlainPayload, payload)
				}
				return
			}

			var got mikov1.CasesClosed
			if err := proto.Unmarshal(payload, &got); err != nil {
				t.Fatalf("failed to unmarshal payload: %v", err)
			}
			if got.GetMikoDecision().GetCaseId() != caseID {
				t.Fatalf("expected case ID %q, got %q", caseID, got.GetMikoDecision().GetCaseId())
			}
			if got.GetMikoDecision().GetAssessment().GetDecision() != tt.ExpectedDecision {
				t.Fatalf("expected decision %v, got %v", tt.ExpectedDecision, got.GetMikoDecision().GetAssessment().GetDecision())
			}
			if got.GetYaotoseDecision().GetAmountEuroMinor() != tt.ExpectedAmountEuroMinor {
				t.Fatalf("expected amount %d, got %d", tt.ExpectedAmountEuroMinor, got.GetYaotoseDecision().GetAmountEuroMinor())
			}
		})
	}
}
