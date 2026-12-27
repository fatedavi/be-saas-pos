package util

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

const testSecret = "0123456789abcdef0123456789abcdef"

func newTestManager(t *testing.T) *TokenManager {
	t.Helper()
	m, err := NewTokenManager(testSecret, 15*time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func TestNewTokenManagerRejectsWeakConfig(t *testing.T) {
	if _, err := NewTokenManager("short", time.Minute); err == nil {
		t.Error("short secret must be rejected")
	}
	if _, err := NewTokenManager(testSecret, 0); err == nil {
		t.Error("zero ttl must be rejected")
	}
}

func TestIssueAndParse(t *testing.T) {
	m := newTestManager(t)
	token, err := m.Issue("user-1", "merchant-1", "owner", false)
	if err != nil {
		t.Fatal(err)
	}
	claims, err := m.Parse(token)
	if err != nil {
		t.Fatal(err)
	}
	if claims.UserID != "user-1" || claims.MerchantID != "merchant-1" || claims.Role != "owner" || claims.TokenID == "" {
		t.Fatalf("unexpected claims: %+v", claims)
	}
}

func TestAccessTokenPayloadIsMinimal(t *testing.T) {
	m := newTestManager(t)
	token, _ := m.Issue("user-1", "merchant-1", "owner", false)
	parsed, _, err := jwt.NewParser().ParseUnverified(token, jwt.MapClaims{})
	if err != nil {
		t.Fatal(err)
	}
	got := parsed.Claims.(jwt.MapClaims)
	allowed := map[string]bool{"sub": true, "mid": true, "role": true, "jti": true, "iat": true, "exp": true, "mcp": true}
	for k := range got {
		if !allowed[k] {
			t.Errorf("unexpected claim %q in JWT payload", k)
		}
	}
}

func TestParseRejectsExpiredToken(t *testing.T) {
	m := newTestManager(t)
	token, _ := m.Issue("user-1", "", "superadmin", false)
	m.now = func() time.Time { return time.Now().Add(16 * time.Minute) }
	if _, err := m.Parse(token); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("want ErrUnauthenticated, got %v", err)
	}
}

func TestParseRejectsTamperedAndForeignTokens(t *testing.T) {
	m := newTestManager(t)
	token, _ := m.Issue("user-1", "merchant-1", "cashier", false)

	other, _ := NewTokenManager("ffffffffffffffffffffffffffffffff", time.Minute)
	if _, err := other.Parse(token); err == nil {
		t.Error("token signed with another secret must be rejected")
	}

	parts := strings.Split(token, ".")
	tampered := parts[0] + "." + parts[1] + "x." + parts[2]
	if _, err := m.Parse(tampered); err == nil {
		t.Error("tampered payload must be rejected")
	}

	// alg=none harus ditolak.
	none := jwt.NewWithClaims(jwt.SigningMethodNone, jwt.RegisteredClaims{Subject: "user-1", ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour))})
	s, _ := none.SignedString(jwt.UnsafeAllowNoneSignatureType)
	if _, err := m.Parse(s); err == nil {
		t.Error("alg=none must be rejected")
	}

	// Algoritma HMAC lain (HS512) juga ditolak: hanya HS256 yang diizinkan.
	hs512 := jwt.NewWithClaims(jwt.SigningMethodHS512, jwt.RegisteredClaims{Subject: "user-1", ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour))})
	s, _ = hs512.SignedString([]byte(testSecret))
	if _, err := m.Parse(s); err == nil {
		t.Error("HS512 must be rejected")
	}

	if _, err := m.Parse(""); err == nil {
		t.Error("empty token must be rejected")
	}
}

func TestHashTokenAndRandomToken(t *testing.T) {
	a, _ := RandomToken(32)
	b, _ := RandomToken(32)
	if a == b || len(a) < 40 {
		t.Fatalf("random tokens must be unique and long: %q %q", a, b)
	}
	if h := HashToken(a); len(h) != 64 || h == a || h != HashToken(a) {
		t.Fatalf("HashToken must be a stable sha256 hex: %q", h)
	}
}

func TestMustChangePasswordClaim(t *testing.T) {
	m := newTestManager(t)
	token, _ := m.Issue("user-1", "merchant-1", "owner", true)
	claims, err := m.Parse(token)
	if err != nil || !claims.MustChangePassword {
		t.Fatalf("claim must round-trip: %+v %v", claims, err)
	}
	token, _ = m.Issue("user-1", "merchant-1", "owner", false)
	if claims, _ := m.Parse(token); claims.MustChangePassword {
		t.Fatal("claim must be false when not required")
	}
}
