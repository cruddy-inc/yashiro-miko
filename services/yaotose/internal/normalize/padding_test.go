package normalize

import (
	"strings"
	"testing"
)

func TestPadTo32(t *testing.T) {
	test := []struct {
		Name           string
		Input          string
		ExpectedOutput string
	}{
		{
			Name:           "Successfully pad shorter string",
			Input:          "miko",
			ExpectedOutput: "miko" + strings.Repeat("\x00", 28),
		},
		{
			Name:           "Successfully preserve 32 byte string",
			Input:          "0123456789abcdef0123456789abcdef",
			ExpectedOutput: "0123456789abcdef0123456789abcdef",
		},
		{
			Name:           "Successfully truncate longer string",
			Input:          "0123456789abcdef0123456789abcdefextra",
			ExpectedOutput: "0123456789abcdef0123456789abcdef",
		},
	}

	for _, tt := range test {
		t.Run(tt.Name, func(t *testing.T) {
			if output := PadTo32(tt.Input); output != tt.ExpectedOutput {
				t.Fatalf("expected %q, got %q", tt.ExpectedOutput, output)
			}
		})
	}
}
