package usecase

import (
	"context"
	"testing"
	"time"
)

func TestRulesDefaultsWhenTableIsEmpty(t *testing.T) {
	r := NewRules(newFakeConfig())
	ctx := context.Background()
	if s := r.Slug(ctx); s.MinLength != 3 || s.MaxLength != 50 || !s.Reserved["api"] || !s.Reserved["admin"] {
		t.Fatalf("slug defaults: %+v", s)
	}
	if p := r.Password(ctx); p.MinLength != 10 || p.MaxLength != 128 {
		t.Fatalf("password defaults: %+v", p)
	}
	if l := r.Login(ctx); l.MaxFailedAttempts != 5 || l.LockDuration != 15*time.Minute {
		t.Fatalf("login defaults: %+v", l)
	}
}

func TestRulesReadValuesFromTable(t *testing.T) {
	cfg := newFakeConfig()
	cfg.rules = map[string]string{
		ruleSlugMinLength: "5", ruleSlugMaxLength: "20", ruleSlugReserved: " Foo , bar ,,",
		rulePasswordMin: "12", rulePasswordMax: "64", ruleMaxFailedLogins: "3", ruleLockMinutes: "30",
		ruleSlugPattern: `^[a-z]+$`,
	}
	r := NewRules(cfg)
	ctx := context.Background()
	s := r.Slug(ctx)
	if s.MinLength != 5 || s.MaxLength != 20 || !s.Reserved["foo"] || !s.Reserved["bar"] || s.Reserved["api"] || len(s.Reserved) != 2 {
		t.Fatalf("slug: %+v", s)
	}
	if msg := s.Validate("abc1d"); msg == "" {
		t.Fatal("custom pattern ^[a-z]+$ must reject digits")
	}
	if msg := s.Validate("abcde"); msg != "" {
		t.Fatalf("valid under custom rules: %q", msg)
	}
	if msg := s.Validate("foo"); msg == "" {
		t.Fatal("reserved word must be rejected")
	}
	if p := r.Password(ctx); p.MinLength != 12 || p.MaxLength != 64 {
		t.Fatalf("password: %+v", p)
	}
	if l := r.Login(ctx); l.MaxFailedAttempts != 3 || l.LockDuration != 30*time.Minute {
		t.Fatalf("login: %+v", l)
	}
}

func TestRulesInvalidValuesFallBackToDefaults(t *testing.T) {
	cfg := newFakeConfig()
	cfg.rules = map[string]string{
		ruleSlugPattern: `([unclosed`, ruleSlugMinLength: "abc", ruleSlugMaxLength: "100000",
		rulePasswordMin:     "1", // di bawah lantai mutlak 8
		ruleMaxFailedLogins: "0", ruleLockMinutes: "-5",
	}
	r := NewRules(cfg)
	ctx := context.Background()
	s := r.Slug(ctx)
	if s.MinLength != 3 || s.MaxLength != 50 || s.Validate("krt-senopati") != "" || s.Validate("Bad Slug") == "" {
		t.Fatalf("slug must fall back to a working default: %+v", s)
	}
	if p := r.Password(ctx); p.MinLength != 10 {
		t.Fatalf("password minimum can never drop below the floor: %+v", p)
	}
	if l := r.Login(ctx); l.MaxFailedAttempts != 5 || l.LockDuration != 15*time.Minute {
		t.Fatalf("login: %+v", l)
	}

	// min lebih besar dari max -> kembali ke bawaan
	cfg.rules = map[string]string{ruleSlugMinLength: "40", ruleSlugMaxLength: "10", rulePasswordMin: "100", rulePasswordMax: "50"}
	r = NewRules(cfg)
	if s := r.Slug(ctx); s.MinLength != 3 || s.MaxLength != 50 {
		t.Fatalf("slug min>max: %+v", s)
	}
	if p := r.Password(ctx); p.MinLength != 10 || p.MaxLength != 128 {
		t.Fatalf("password min>max: %+v", p)
	}
}

func TestSlugRuleCannotBeLoosenedBelowSafeCharset(t *testing.T) {
	cfg := newFakeConfig()
	cfg.rules = map[string]string{ruleSlugPattern: `.*`, ruleSlugReserved: ""}
	s := NewRules(cfg).Slug(context.Background())
	for _, bad := range []string{"a/b", "a b c", "../x", "a.b", "A-b", "a_b", "kopí"} {
		if s.Validate(bad) == "" {
			t.Errorf("%q must stay rejected even with a permissive pattern", bad)
		}
	}
}

func TestRulesCacheAndFailureHandling(t *testing.T) {
	cfg := newFakeConfig()
	r := NewRules(cfg)
	now := time.Date(2026, 12, 27, 10, 0, 0, 0, time.UTC)
	r.cache.now = func() time.Time { return now }
	ctx := context.Background()

	r.Login(ctx)
	r.Login(ctx)
	r.Password(ctx)
	if cfg.ruleCalls != 1 {
		t.Fatalf("rules must be cached within the TTL, db calls = %d", cfg.ruleCalls)
	}

	cfg.rules[ruleMaxFailedLogins] = "9"
	if r.Login(ctx).MaxFailedAttempts != 5 {
		t.Fatal("change must not be visible before the TTL expires")
	}
	now = now.Add(rulesCacheTTL + time.Second)
	if r.Login(ctx).MaxFailedAttempts != 9 {
		t.Fatal("change must be visible after the TTL")
	}

	// DB error setelah cache terisi: pakai nilai lama.
	cfg.rulesErr = errBoom
	now = now.Add(2 * rulesCacheTTL)
	if r.Login(ctx).MaxFailedAttempts != 9 {
		t.Fatal("stale rules must be used when reload fails")
	}

	// DB error tanpa cache sama sekali: nilai bawaan, bukan panic atau nol.
	fresh := NewRules(&fakeConfigRepo{rulesErr: errBoom})
	if l := fresh.Login(ctx); l.MaxFailedAttempts != 5 || l.LockDuration != 15*time.Minute {
		t.Fatalf("defaults expected when nothing is cached: %+v", l)
	}
}
