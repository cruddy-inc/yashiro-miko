package normalize

import (
	"context"
	"pkg/intercept"
	"testing"
	"time"
	"tsubaki/domain"
)

func TestAmountToCent(t *testing.T) {
	test := []struct {
		Name           string
		Amount         string
		ExpectedOutput string
	}{
		{
			Name:           "Sucessfully convert a 2dp to cent",
			Amount:         "8537.54",
			ExpectedOutput: "853754",
		},
		{
			Name:           "Successfully convert a 1dp to cent",
			Amount:         "943212.5",
			ExpectedOutput: "94321250",
		},
		{
			Name:           "Successfully convert a 6dp to cent",
			Amount:         "84.123456",
			ExpectedOutput: "8412",
		},
		{
			Name:           "Failing due to invalid amount",
			Amount:         "952a.23",
			ExpectedOutput: "",
		},
	}

	for _, tt := range test {
		t.Run(tt.Name, func(t *testing.T) {
			if output := AmountToCent(tt.Amount); output != tt.ExpectedOutput {
				t.Fatalf("expected %q, got %q", tt.ExpectedOutput, output)
			}
		})
	}
}

func TestAmountToEurCent(t *testing.T) {
	ctx := context.Background()
	a := AmountNew(intercept.LoadFunc[domain.Currency](func() *domain.Currency {
		return &domain.Currency{
			Rate: map[string]float64{
				"EUR": 1.00,
				"UAH": 0.020,
				"USD": 0.92,
			},
			UpdatedAt: time.Now().String(),
		}
	}))

	test := []struct {
		Name           string
		Amount         string
		Currency       string
		ExpectedOutput int64
	}{
		{
			Name:           "Successfully convert 30 USD",
			Amount:         "3000",
			Currency:       "USD",
			ExpectedOutput: 2760,
		},
		{
			Name:           "Successfully convert 2500 UAH",
			Amount:         "250000",
			Currency:       "UAH",
			ExpectedOutput: 5000,
		},
		{
			Name:           "Successfully give back EUR",
			Amount:         "5200",
			Currency:       "EUR",
			ExpectedOutput: 5200,
		},
		{
			Name:           "Fail due to invalid currency",
			Amount:         "20000",
			Currency:       "MIKO",
			ExpectedOutput: 0.0,
		},
	}

	for _, tt := range test {
		t.Run(tt.Name, func(t *testing.T) {
			if output, _ := a.AmountToEurCent(ctx, tt.Amount, tt.Currency); output != tt.ExpectedOutput {
				t.Fatalf("expected %d, got %d", tt.ExpectedOutput, output)
			}
		})
	}
}
