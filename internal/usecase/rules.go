package usecase

import (
	"context"
	"log/slog"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/fatedavi/be-saas-pos/util"
)

// Kunci aturan di tabel system_configs. Nilainya dibaca BE; nilai bawaan di bawah
// dipakai bila baris hilang atau nilainya tidak valid (dengan peringatan di log).
const (
	ruleSlugPattern     = "merchant.slug.pattern"
	ruleSlugMinLength   = "merchant.slug.min_length"
	ruleSlugMaxLength   = "merchant.slug.max_length"
	ruleSlugReserved    = "merchant.slug.reserved"
	rulePasswordMin     = "password.min_length"
	rulePasswordMax     = "password.max_length"
	ruleMaxFailedLogins = "auth.max_failed_attempts"
	ruleLockMinutes     = "auth.lock_duration_minutes"

	defaultSlugPattern  = `^[a-z0-9]+(-[a-z0-9]+)*$`
	defaultSlugReserved = "api,admin,public,platform,health,healthz,auth,static,assets,www"

	rulesCacheTTL = time.Minute

	// Batas keamanan yang tidak bisa dilonggarkan lewat tabel.
	absolutePasswordMin = 8
	maxSlugLength       = 100 // kolom slug varchar(255), URL tetap wajar
)

var allRuleKeys = []string{
	ruleSlugPattern, ruleSlugMinLength, ruleSlugMaxLength, ruleSlugReserved,
	rulePasswordMin, rulePasswordMax, ruleMaxFailedLogins, ruleLockMinutes,
}

// slugSafe adalah syarat mutlak slug (dipakai di URL dan QR), apa pun isi aturan.
var slugSafe = regexp.MustCompile(`^[a-z0-9-]+$`)

type SlugRule struct {
	Pattern   *regexp.Regexp
	MinLength int
	MaxLength int
	Reserved  map[string]bool
}

type PasswordRule struct {
	MinLength int
	MaxLength int
}

type LoginRule struct {
	MaxFailedAttempts int
	LockDuration      time.Duration
}

type ruleSet struct {
	Slug     SlugRule
	Password PasswordRule
	Login    LoginRule
}

// Rules menyediakan aturan validasi yang dibaca dari database dan di-cache 1 menit.
type Rules struct {
	cache *ttlCache[ruleSet]
}

func NewRules(repo ruleRepository) *Rules {
	return &Rules{cache: newTTLCache(rulesCacheTTL, func(ctx context.Context) (ruleSet, error) {
		values, err := repo.GetRuleValues(ctx, allRuleKeys)
		if err != nil {
			return ruleSet{}, err
		}
		return parseRules(ctx, values), nil
	})}
}

func (r *Rules) get(ctx context.Context) ruleSet {
	rs, err := r.cache.get(ctx)
	if err != nil {
		slog.WarnContext(ctx, "cannot load rules, using built-in defaults", "error", err)
		return parseRules(ctx, nil)
	}
	return rs
}

func (r *Rules) Slug(ctx context.Context) SlugRule         { return r.get(ctx).Slug }
func (r *Rules) Password(ctx context.Context) PasswordRule { return r.get(ctx).Password }
func (r *Rules) Login(ctx context.Context) LoginRule       { return r.get(ctx).Login }

// parseRules mengubah nilai teks menjadi aturan bertipe. Nilai yang hilang atau tidak
// masuk akal diganti nilai bawaan.
func parseRules(ctx context.Context, v map[string]string) ruleSet {
	warn := func(key, why string) {
		slog.WarnContext(ctx, "invalid rule value, using default", "key", key, "reason", why)
	}
	intRule := func(key string, def, lo, hi int) int {
		raw, ok := v[key]
		if !ok {
			return def
		}
		n, err := strconv.Atoi(strings.TrimSpace(raw))
		if err != nil || n < lo || n > hi {
			warn(key, "must be an integer between "+strconv.Itoa(lo)+" and "+strconv.Itoa(hi))
			return def
		}
		return n
	}

	var rs ruleSet

	pattern := regexp.MustCompile(defaultSlugPattern)
	if raw, ok := v[ruleSlugPattern]; ok {
		if re, err := regexp.Compile(raw); err != nil {
			warn(ruleSlugPattern, "does not compile")
		} else {
			pattern = re
		}
	}
	rs.Slug = SlugRule{
		Pattern:   pattern,
		MinLength: intRule(ruleSlugMinLength, 3, 1, maxSlugLength),
		MaxLength: intRule(ruleSlugMaxLength, 50, 1, maxSlugLength),
		Reserved:  map[string]bool{},
	}
	if rs.Slug.MinLength > rs.Slug.MaxLength {
		warn(ruleSlugMinLength, "greater than max_length")
		rs.Slug.MinLength, rs.Slug.MaxLength = 3, 50
	}
	reserved, ok := v[ruleSlugReserved]
	if !ok {
		reserved = defaultSlugReserved
	}
	for _, w := range strings.Split(reserved, ",") {
		if w = strings.ToLower(strings.TrimSpace(w)); w != "" {
			rs.Slug.Reserved[w] = true
		}
	}

	rs.Password = PasswordRule{
		MinLength: intRule(rulePasswordMin, 10, absolutePasswordMin, util.MaxPasswordLength),
		MaxLength: intRule(rulePasswordMax, 128, absolutePasswordMin, util.MaxPasswordLength),
	}
	if rs.Password.MinLength > rs.Password.MaxLength {
		warn(rulePasswordMin, "greater than max_length")
		rs.Password = PasswordRule{MinLength: 10, MaxLength: 128}
	}

	rs.Login = LoginRule{
		MaxFailedAttempts: intRule(ruleMaxFailedLogins, 5, 1, 100),
		LockDuration:      time.Duration(intRule(ruleLockMinutes, 15, 1, 24*60)) * time.Minute,
	}
	return rs
}

// Validate mengembalikan pesan error, atau "" bila slug valid.
func (s SlugRule) Validate(slug string) string {
	switch {
	case slug == "":
		return "is required"
	case len(slug) < s.MinLength || len(slug) > s.MaxLength:
		return "must be " + strconv.Itoa(s.MinLength) + "-" + strconv.Itoa(s.MaxLength) + " characters"
	case slug != strings.ToLower(slug):
		return "must be lowercase"
	case strings.ContainsAny(slug, " \t\r\n"):
		return "must not contain spaces"
	case !slugSafe.MatchString(slug) || !s.Pattern.MatchString(slug):
		return "may only contain lowercase letters, digits and single hyphens (not at the start or end)"
	case s.Reserved[slug]:
		return "is reserved"
	}
	return ""
}
