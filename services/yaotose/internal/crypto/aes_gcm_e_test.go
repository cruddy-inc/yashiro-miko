package crypto

import (
	"crypto/aes"
	"crypto/cipher"
	"testing"
)

func TestEncryptVaultIban(t *testing.T) {
	secretKey := []byte("fddbc3332c52489cf713dfc5c2bad73f")

	test := []struct {
		Name           string
		SecretKey      []byte
		Iban           string
		ExpectedOutput string
		WantError      bool
	}{
		{
			Name:           "Successfully encrypt",
			SecretKey:      secretKey,
			Iban:           "shiori oumi",
			ExpectedOutput: "shiori oumi",
		},
		{
			Name:      "Failing due to invalid secret key",
			SecretKey: []byte("invalid"),
			Iban:      "shiori oumi",
			WantError: true,
		},
	}

	for _, tt := range test {
		t.Run(tt.Name, func(t *testing.T) {
			output, err := EncryptVaultIban(tt.SecretKey, tt.Iban)
			if tt.WantError {
				if err == nil {
					t.Fatal("expected an error, got nil")
				}
				if output != nil {
					t.Fatalf("expected nil output, got %x", output)
				}
				return
			}
			if err != nil {
				t.Fatalf("expected no error, got %v", err)
			}

			block, err := aes.NewCipher(tt.SecretKey)
			if err != nil {
				t.Fatalf("failed to create AES cipher: %v", err)
			}
			aesgcm, err := cipher.NewGCM(block)
			if err != nil {
				t.Fatalf("failed to create GCM cipher: %v", err)
			}
			if len(output) < aesgcm.NonceSize() {
				t.Fatalf("expected output to contain a nonce, got %d bytes", len(output))
			}

			nonce := output[:aesgcm.NonceSize()]
			ciphertext := output[aesgcm.NonceSize():]
			decrypted, err := aesgcm.Open(nil, nonce, ciphertext, nil)
			if err != nil {
				t.Fatalf("failed to decrypt output: %v", err)
			}
			if string(decrypted) != tt.ExpectedOutput {
				t.Fatalf("expected %q, got %q", tt.ExpectedOutput, decrypted)
			}
		})
	}
}
