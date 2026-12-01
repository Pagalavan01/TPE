package utils

import "testing"

func TestHashPINConsistency(t *testing.T) {
	hash1 := HashPIN("1234")
	hash2 := HashPIN("1234")

	if hash1 == "" {
		t.Fatal("expected non-empty hash")
	}
	if len(hash1) != 64 {
		t.Fatalf("expected 64-character SHA-256 hex string, got %d", len(hash1))
	}
	if hash1 == "1234" {
		t.Fatal("expected hashed PIN to differ from plaintext")
	}
	if hash1 != hash2 {
		t.Fatalf("expected consistent hash for identical PINs: %q != %q", hash1, hash2)
	}
}

func TestHashPINDifferentInputs(t *testing.T) {
	hash1 := HashPIN("1234")
	hash2 := HashPIN("5678")

	if hash1 == hash2 {
		t.Fatalf("expected different PINs to produce different hashes, both produced %q", hash1)
	}
}

func TestVerifyPIN(t *testing.T) {
	storedHash := HashPIN("1234")

	if !VerifyPIN("1234", storedHash) {
		t.Fatal("expected VerifyPIN to succeed for matching PIN")
	}
	if VerifyPIN("9999", storedHash) {
		t.Fatal("expected VerifyPIN to fail for incorrect PIN")
	}
	if VerifyPIN("1234", "") {
		t.Fatal("expected VerifyPIN to fail for empty stored hash")
	}
}
