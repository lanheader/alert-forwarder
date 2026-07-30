package webauth

import (
	"testing"

	"golang.org/x/crypto/bcrypt"
)

func TestComparePasswordHash(t *testing.T) {
	hash, err := bcrypt.GenerateFromPassword([]byte("correct-password"), bcrypt.MinCost)
	if err != nil {
		t.Fatalf("GenerateFromPassword returned error: %v", err)
	}

	if err := ComparePasswordHash(string(hash), "correct-password"); err != nil {
		t.Fatalf("expected correct password to match, got error: %v", err)
	}

	if err := ComparePasswordHash(string(hash), "wrong-password"); err == nil {
		t.Fatalf("expected wrong password to fail")
	}
}
