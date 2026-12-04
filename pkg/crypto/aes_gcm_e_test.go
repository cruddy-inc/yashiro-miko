package crypto

import (
	"reflect"
	"testing"
)

func TestEncryptVaultIban(t *testing.T) {
	secretKey := []byte("fddbc3332c52489cf713dfc5c2bad73f")

	test := []struct {
		Name            string
		SecretKey       []byte
		Iban            string
		ExpectedOutput  []byte
		ExpectedFailure bool
	}{
		{
			Name:           "Successfully encrypt",
			SecretKey:      secretKey,
			Iban:           "shiori oumi",
			ExpectedOutput: []byte("shiori oumi"),
		},
		{
			Name:            "Failing due to invalid secret key",
			SecretKey:       []byte("invalid"),
			Iban:            "shiori oumi",
			ExpectedOutput:  nil,
			ExpectedFailure: true,
		},
	}

	for _, tt := range test {
		t.Run(tt.Name, func(t *testing.T) {
			encrypted, err := EncryptVaultIban(tt.SecretKey, tt.Iban)
			if tt.ExpectedFailure {
				if err == nil || !reflect.DeepEqual(encrypted, tt.ExpectedOutput) {
					t.Fatalf("expected encryption to fail with nil output, got %q and error %v", encrypted, err)
				}
				return
			}

			if err != nil {
				t.Fatalf("failed to encrypt: %v", err)
			}

			output, err := Decrypt(string(tt.SecretKey), encrypted)
			if err != nil {
				t.Fatalf("failed to decrypt: %v", err)
			}
			if output != string(tt.ExpectedOutput) {
				t.Fatalf("expected %q, got %q", string(tt.ExpectedOutput), output)
			}
		})
	}
}
