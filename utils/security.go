package utils

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
)

// HashPIN computes the SHA-256 digest of a PIN and returns its lowercase hexadecimal encoding.
func HashPIN(pin string) string {
	sum := sha256.Sum256([]byte(pin))
	return hex.EncodeToString(sum[:])
}

// VerifyPIN hashes the supplied PIN and compares it to storedHash in constant time.
func VerifyPIN(pin string, storedHash string) bool {
	computedHash := HashPIN(pin)
	return subtle.ConstantTimeCompare([]byte(computedHash), []byte(storedHash)) == 1
}
