package crypto

import "testing"

func TestDecrypt(t *testing.T) {
	secretKey := "fddbc3332c52489cf713dfc5c2bad73f"
	plaintext := "shiori oumi"
	ciphertext, err := EncryptVaultIban([]byte(secretKey), plaintext)
	if err != nil {
		t.Fatalf("failed to encrypt test plaintext: %v", err)
	}

	tests := []struct {
		name            string
		secretKey       string
		ciphertext      []byte
		expectedOutput  string
		expectedFailure bool
	}{
		{
			name:           "Successfully decrypt",
			secretKey:      secretKey,
			ciphertext:     ciphertext,
			expectedOutput: plaintext,
		},
		{
			name:            "Failing due to invalid secret key",
			secretKey:       "invalid",
			ciphertext:      ciphertext,
			expectedFailure: true,
		},
		{
			name:            "Failing due to short ciphertext",
			secretKey:       secretKey,
			ciphertext:      []byte{1},
			expectedFailure: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			output, err := Decrypt(tt.secretKey, tt.ciphertext)
			if tt.expectedFailure {
				if err == nil {
					t.Fatalf("expected decryption to fail, got %q", output)
				}
				return
			}
			if err != nil {
				t.Fatalf("failed to decrypt: %v", err)
			}
			if output != tt.expectedOutput {
				t.Fatalf("expected %q, got %q", tt.expectedOutput, output)
			}
		})
	}
}
