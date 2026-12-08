package crypto

import (
	"encoding/hex"
	"testing"
)

func TestHMAC(t *testing.T) {
	secret := "fddbc3332c52489cf713dfc5c2bad73f14acbae745f4753e1b9e569d65939e25"
	secretKey, err := hex.DecodeString(secret)
	if err != nil {
		t.Fatalf("failed decode string: %v", err)
	}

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
			ExpectedOutput: "1439768dd5457f0d399e3625b930ce85e859fe9a67e0fd5b4eb9ac61d9fbe104",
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
