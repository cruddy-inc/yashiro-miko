package crypto

import "testing"

func TestHMAC(t *testing.T) {
	secretKey := []byte("fddbc3332c52489cf713dfc5c2bad73f14acbae745f4753e1b9e569d65939e25")

	test := []struct {
		Name           string
		SecretKey      []byte
		Iban           string
		ExpectedOutput string
	}{
		{
			Name:           "Successfully hash",
			SecretKey:      secretKey,
			Iban:           "shiori oumi",
			ExpectedOutput: "a1f40ab1132e936ecba82a9383cb223f6fe541a2c6a4ae2d09c492d816903382",
		},
		{
			Name:           "Failing due to nil secret key",
			SecretKey:      nil,
			Iban:           "shiori oumi",
			ExpectedOutput: "",
		},
		{
			Name:           "Failing due to empty secret key",
			SecretKey:      []byte{},
			Iban:           "shiori oumi",
			ExpectedOutput: "",
		},
	}

	for _, tt := range test {
		t.Run(tt.Name, func(t *testing.T) {
			if output := HMAC(tt.SecretKey, tt.Iban); output != tt.ExpectedOutput {
				t.Fatalf("expected %q, got %q", tt.ExpectedOutput, output)
			}
		})
	}
}
