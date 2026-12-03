package normalize

import "testing"

func TestNormalizeIban(t *testing.T) {
	norwayIban := "NO9386011117947"
	polandIban := "PL61109010140000071219812874"
	invalidIban := "Watatabe"

	test := []struct {
		Name           string
		Iban           string
		ExpectedOutput string
	}{
		{
			Name:           "Successfully passing the Norway Iban",
			Iban:           norwayIban,
			ExpectedOutput: norwayIban,
		},
		{
			Name:           "Successfully passing the Poland Iban",
			Iban:           polandIban,
			ExpectedOutput: polandIban,
		},
		{
			Name:           "Failing due to invalid Iban",
			Iban:           invalidIban,
			ExpectedOutput: "",
		},
		{
			Name:           "Successfully cleaning the Iban",
			Iban:           "NO938¬60®11¯1179¤47",
			ExpectedOutput: "",
		},
	}

	for _, tt := range test {
		t.Run(tt.Name, func(t *testing.T) {
			if output, _ := NormalizeIBAN(tt.Iban); output != tt.ExpectedOutput {
				t.Fatalf("expected %q, got %q", tt.ExpectedOutput, output)
			}
		})

	}
}
