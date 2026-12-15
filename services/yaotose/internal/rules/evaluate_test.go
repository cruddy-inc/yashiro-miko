package rules

import (
	"maps"
	"reflect"
	"testing"
	"time"
	"yaotose/internal/domain"
)

func TestEvaluate(t *testing.T) {
	e, err := NewEngine("yaotose_test")
	if err != nil {
		t.Fatalf("Failed to fetch engine: %v", err)
	}

	allowEval := map[string]any{
		"remote_access_detected": false,
		"active_phone_call":      false,
		"known_payee":            false,
		"amount_eur_minor":       1200,
		"payee_verification":     "MATCH",
		"n_payments":             2,
		"max_minor":              4200,
		"now":                    time.Now().Unix(),
		"first_transaction":      time.Now().Unix() - 3600,
		"last_transaction":       time.Now().Unix() - 10800,
		"segment":                "MASS",
		"count_1h":               0,
		"sum_1h":                 0,
		"count_24h":              1,
		"sum_24h":                1200,
	}

	stepUpEval := maps.Clone(allowEval)
	stepUpEval["payee_verification"] = "NO_MATCH"
	stepUpEval["active_phone_call"] = true
	stepUpEval["amount_eur_minor"] = 25000

	holdEval := maps.Clone(allowEval)
	holdEval["remote_access_detected"] = true
	holdEval["active_phone_call"] = true

	blockEval := maps.Clone(allowEval)
	blockEval["remote_access_detected"] = true
	blockEval["active_phone_call"] = false
	blockEval["payee_verification"] = "NO_MATCH"
	blockEval["amount_eur_minor"] = 150000

	test := []struct {
		Name           string
		Input          map[string]any
		ExpectedOutput *domain.Verdict
	}{
		{
			Name:  "Successfully pass with ALLOW",
			Input: allowEval,
			ExpectedOutput: &domain.Verdict{
				SuspicionAlert: nil,
				Weight:         0,
				Decision:       "ALLOW",
			},
		},
		{
			Name:  "Successfully pass with STEP_UP",
			Input: stepUpEval,
			ExpectedOutput: &domain.Verdict{
				SuspicionAlert: []string{"R003", "R004"},
				Weight:         50,
				Decision:       "STEP_UP",
			},
		},
		{
			Name:  "Successfully pass with HOLD",
			Input: holdEval,
			ExpectedOutput: &domain.Verdict{
				SuspicionAlert: []string{"R001"},
				Weight:         0,
				Decision:       "HOLD",
			},
		},
		{
			Name:  "Successfully pass with BLOCK",
			Input: blockEval,
			ExpectedOutput: &domain.Verdict{
				SuspicionAlert: []string{"R002", "R005", "R006"},
				Weight:         120,
				Decision:       "BLOCK",
			},
		},
		{
			Name:           "Failing due to missing assignment",
			Input:          nil,
			ExpectedOutput: nil,
		},
	}

	for _, tt := range test {
		t.Run(tt.Name, func(t *testing.T) {
			verdict, err := e.Evaluate(tt.Input)
			if tt.ExpectedOutput == nil && err == nil {
				t.Fatalf("expected error, got nil and %v", verdict)
			}
			if !reflect.DeepEqual(verdict, tt.ExpectedOutput) {
				t.Fatalf("expected \n%v, got \n%v", tt.ExpectedOutput, verdict)
			}
		})
	}
}
