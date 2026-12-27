package util

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// MinJWTSecretLength adalah panjang minimum secret HS256 (256 bit).
const MinJWTSecretLength = 32

// AccessClaims adalah isi access token. Sengaja minimal: payload JWT hanya
// ditandatangani, tidak dienkripsi, sehingga bisa dibaca siapa pun.
type AccessClaims struct {
	UserID     string // sub
	MerchantID string // mid, kosong untuk user platform
	Role       string // role
	TokenID    string // jti
	ExpiresAt  time.Time
	// MustChangePassword (claim mcp) true selama user masih memakai password sementara.
	MustChangePassword bool
}

type jwtClaims struct {
	MerchantID         string `json:"mid,omitempty"`
	Role               string `json:"role"`
	MustChangePassword bool   `json:"mcp,omitempty"`
	jwt.RegisteredClaims
}

// TokenManager menerbitkan dan memverifikasi access token (JWT HS256).
type TokenManager struct {
	secret []byte
	ttl    time.Duration
	now    func() time.Time
}

func NewTokenManager(secret string, ttl time.Duration) (*TokenManager, error) {
	if len(secret) < MinJWTSecretLength {
		return nil, fmt.Errorf("JWT secret must be at least %d characters", MinJWTSecretLength)
	}
	if ttl <= 0 {
		return nil, errors.New("access token ttl must be positive")
	}
	return &TokenManager{secret: []byte(secret), ttl: ttl, now: time.Now}, nil
}

// TTL mengembalikan umur access token.
func (m *TokenManager) TTL() time.Duration { return m.ttl }

// Issue membuat access token baru untuk user.
func (m *TokenManager) Issue(userID, merchantID, role string, mustChangePassword bool) (string, error) {
	jti, err := RandomToken(16)
	if err != nil {
		return "", err
	}
	now := m.now()
	claims := jwtClaims{
		MerchantID:         merchantID,
		Role:               role,
		MustChangePassword: mustChangePassword,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   userID,
			ID:        jti,
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(m.ttl)),
		},
	}
	return jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(m.secret)
}

// Parse memverifikasi tanda tangan, algoritma, dan masa berlaku token.
func (m *TokenManager) Parse(token string) (AccessClaims, error) {
	var claims jwtClaims
	parsed, err := jwt.ParseWithClaims(token, &claims, func(*jwt.Token) (any, error) {
		return m.secret, nil
	},
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}), // tolak alg=none dan alg lain
		jwt.WithTimeFunc(m.now),
		jwt.WithExpirationRequired(),
	)
	if err != nil || !parsed.Valid || claims.Subject == "" {
		return AccessClaims{}, ErrUnauthenticated
	}
	return AccessClaims{
		UserID:     claims.Subject,
		MerchantID: claims.MerchantID,
		Role:       claims.Role,
		TokenID:    claims.ID,
		ExpiresAt:  claims.ExpiresAt.Time,

		MustChangePassword: claims.MustChangePassword,
	}, nil
}

// RandomToken menghasilkan token acak (base64url) dari n byte entropi.
func RandomToken(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("generate random token: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

// HashToken mengembalikan SHA-256 (hex) dari token. Dipakai untuk menyimpan
// refresh token: yang masuk database hanya hash-nya.
func HashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}
