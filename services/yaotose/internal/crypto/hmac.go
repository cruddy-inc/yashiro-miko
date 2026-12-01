package crypto

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
)

func HMAC(secretKey []byte, normalizedIBAN string) string {
	match := hmac.New(sha256.New, secretKey)
	match.Write([]byte(normalizedIBAN))
	return hex.EncodeToString(match.Sum(nil))
}
