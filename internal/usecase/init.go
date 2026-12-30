package usecase

import (
	"context"
	"fmt"
	"time"

	"github.com/fatedavi/be-saas-pos/init/config"
	"github.com/fatedavi/be-saas-pos/internal/entity"
	"github.com/fatedavi/be-saas-pos/util"
)

type usecase struct {
	config    config.Main
	auth      authRepository
	merchants merchantRepository
	audit     auditRepository
	rules     *Rules
	statuses  *ttlCache[statusSet]
	tokens    *util.TokenManager
	now       func() time.Time
	// dummyHash dipakai untuk menyamakan waktu respons saat email tidak ditemukan,
	// agar penyerang tidak bisa menebak email terdaftar dari kecepatan respons.
	dummyHash string
}

// NewUsecase builds the usecase used by the HTTP handler.
// Add each repository as an explicit parameter; no DI framework.
func NewUsecase(config config.Main, auth authRepository, merchants merchantRepository, reference configRepository, audit auditRepository) (usecase, error) {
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
		audit:     audit,
		rules:     NewRules(reference),
		statuses: newTTLCache(referenceCacheTTL, func(ctx context.Context) (statusSet, error) {
			list, err := reference.ListMerchantStatuses(ctx)
			if err != nil {
				return statusSet{}, err
			}
			set := statusSet{list: list, byCode: make(map[string]entity.MerchantStatus, len(list))}
			for _, st := range list {
				set.byCode[st.StatusCode] = st
			}
			return set, nil
		}),
		tokens:    tokens,
		now:       time.Now,
		dummyHash: dummy,
	}, nil
}

const referenceCacheTTL = time.Minute

// statusSet adalah master status merchant yang sedang di-cache.
type statusSet struct {
	list   []entity.MerchantStatus
	byCode map[string]entity.MerchantStatus
}
