package usecase

import (
	"fmt"
	"time"

	"github.com/fatedavi/be-saas-pos/init/config"
	"github.com/fatedavi/be-saas-pos/util"
)

type usecase struct {
	config    config.Main
	auth      authRepository
	merchants merchantRepository
	tokens    *util.TokenManager
	now       func() time.Time
	// dummyHash dipakai untuk menyamakan waktu respons saat email tidak ditemukan,
	// agar penyerang tidak bisa menebak email terdaftar dari kecepatan respons.
	dummyHash string
}

// NewUsecase builds the usecase used by the HTTP handler.
// Add each repository as an explicit parameter; no DI framework.
func NewUsecase(config config.Main, auth authRepository, merchants merchantRepository) (usecase, error) {
	tokens, err := util.NewTokenManager(config.Auth.JWTSecret, config.Auth.AccessTokenTTL)
	if err != nil {
		return usecase{}, fmt.Errorf("init token manager: %w", err)
	}
	dummy, err := util.HashPassword("dummy-password-for-timing")
	if err != nil {
		return usecase{}, fmt.Errorf("init dummy hash: %w", err)
	}
	return usecase{
		config:    config,
		auth:      auth,
		merchants: merchants,
		tokens:    tokens,
		now:       time.Now,
		dummyHash: dummy,
	}, nil
}
