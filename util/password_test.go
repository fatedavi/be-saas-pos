package util

import (
	"strings"
	"testing"
)

func TestHashAndVerifyPassword(t *testing.T) {
	hash, err := HashPassword("S3cret-pass!")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(hash, "$argon2id$v=19$m=19456,t=2,p=1$") {
		t.Fatalf("unexpected hash format: %s", hash)
	}
	if strings.Contains(hash, "S3cret") {
		t.Fatal("hash must not contain the plaintext")
	}

	ok, err := VerifyPassword("S3cret-pass!", hash)
	if err != nil || !ok {
		t.Fatalf("correct password rejected: ok=%v err=%v", ok, err)
	}
	ok, err = VerifyPassword("wrong", hash)
	if err != nil || ok {
		t.Fatalf("wrong password accepted: ok=%v err=%v", ok, err)
	}
}

func TestHashPasswordUsesRandomSalt(t *testing.T) {
	a, _ := HashPassword("same")
	b, _ := HashPassword("same")
	if a == b {
		t.Fatal("two hashes of the same password must differ (random salt)")
	}
}

func TestVerifyPasswordRejectsMalformedHash(t *testing.T) {
	for _, h := range []string{
		"",
		"plaintext",
		"$bcrypt$v=19$m=1,t=1,p=1$c2FsdA$aGFzaA",
		"$argon2id$v=19$m=19456,t=2,p=1$%%%$aGFzaA",
		"$argon2id$v=19$m=999999999,t=2,p=1$c2FsdA$aGFzaA", // memori berlebihan
		"$argon2id$v=19$m=19456,t=99,p=1$c2FsdA$aGFzaA",    // waktu berlebihan
		"$argon2id$v=18$m=19456,t=2,p=1$c2FsdA$aGFzaA",     // versi salah
	} {
		if ok, err := VerifyPassword("x", h); ok || err == nil {
			t.Errorf("hash %q: want error and ok=false, got ok=%v err=%v", h, ok, err)
		}
	}
}

func TestRandomPassword(t *testing.T) {
	seen := map[string]bool{}
	for i := 0; i < 50; i++ {
		p, err := RandomPassword(16)
		if err != nil || len(p) != 16 {
			t.Fatalf("len/err: %q %v", p, err)
		}
		for _, c := range p {
			if !strings.ContainsRune(passwordAlphabet, c) {
				t.Fatalf("char %q outside alphabet", c)
			}
		}
		if seen[p] {
			t.Fatal("duplicate password")
		}
		seen[p] = true
	}
	if strings.ContainsAny(passwordAlphabet, "0O1lI") {
		t.Fatal("ambiguous characters must be excluded")
	}
}
