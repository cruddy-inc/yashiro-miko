package normalize

import "testing"

func TestBankIdentifier(t *testing.T) {
	italyIban := "IT60X0542811101000000123456"
	ukraineIban := "UA213223130000026007233566001"
	norwayIban := "NO9386011117947"
	polandIban := "PL61109010140000071219812874"

	test := []struct {
		Name           string
		Iban           string
		ExpectedOutput string
	}{
		{
			Name:           "Successfully passing the Italian Iban",
			Iban:           italyIban,
			ExpectedOutput: "05428",
		},
		{
			Name:           "Successfully passing the Ukrainian Iban",
			Iban:           ukraineIban,
			ExpectedOutput: "322313",
		},
		{
			Name:           "Successfully passing the Norawy Iban",
			Iban:           norwayIban,
			ExpectedOutput: "8601",
		},
		{
			Name:           "Successfully passing the Poland Iban",
			Iban:           polandIban,
			ExpectedOutput: "10901014",
		},
		{
			Name:           "Getting empty string due to mock Iban",
			Iban:           "With love to Watatabe",
			ExpectedOutput: "",
		},
	}

	for _, tt := range test {
		t.Run(tt.Name, func(t *testing.T) {
			output := GetBankIdentifier(tt.Iban)
			if output != tt.ExpectedOutput {
				t.Fatalf("expected %q, got %q", tt.ExpectedOutput, output)
			}
		})
	}
}
