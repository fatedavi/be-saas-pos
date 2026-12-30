package usecase

import (
	"context"
	"errors"
	"testing"

	"github.com/fatedavi/be-saas-pos/internal/entity"
	"github.com/fatedavi/be-saas-pos/util"
)

// Merchant A (m1) dan B (m2) dengan data berbeda di repository yang sama.
func newTenantUsecase(t *testing.T, statusOfA string) (usecase, *fakeMerchantRepo, *fakeAuthRepo) {
	t.Helper()
	u, authRepo, _ := newTestUsecase(t, statusOfA)
	authRepo.merchants["m2"] = entity.Merchant{MerchantID: "m2", Name: "Merchant B", Slug: "b", Status: "ACTIVE", PlanID: 1, IsActive: true}
	repo := &fakeMerchantRepo{merchants: map[string]entity.PlatformMerchant{
		"m1": {MerchantID: "m1", Name: "Kopi Ruang Tenang", Slug: "krt", Status: "ACTIVE"},
		"m2": {MerchantID: "m2", Name: "Merchant B", Slug: "b", Status: "ACTIVE"},
	}}
	u.merchants = repo
	return u, repo, authRepo
}

func TestTenantUserOnlySeesOwnMerchant(t *testing.T) {
	u, repo, _ := newTenantUsecase(t, "ACTIVE")
	for _, tc := range []struct {
		actor util.AccessClaims
		want  string
	}{
		{util.AccessClaims{UserID: "a", MerchantID: "m1", Role: "owner"}, "m1"},
		{util.AccessClaims{UserID: "b", MerchantID: "m2", Role: "cashier"}, "m2"},
	} {
		got, err := u.GetMerchantInfo(context.Background(), tc.actor)
		if err != nil || got.MerchantID != tc.want {
			t.Fatalf("%s must see only %s: %+v %v", tc.actor.UserID, tc.want, got, err)
		}
	}
	if len(repo.tenantSeen) != 2 || repo.tenantSeen[0] != "m1" || repo.tenantSeen[1] != "m2" {
		t.Fatalf("repository must be called with the tenant from the token: %v", repo.tenantSeen)
	}
}

func TestTenantIgnoresMerchantInContext(t *testing.T) {
	// Sekalipun context dari luar sudah membawa tenant lain, usecase menimpanya dengan klaim token.
	u, _, _ := newTenantUsecase(t, "ACTIVE")
	ctx := util.WithTenant(context.Background(), "m2")
	got, err := u.GetMerchantInfo(ctx, util.AccessClaims{UserID: "a", MerchantID: "m1", Role: "owner"})
	if err != nil || got.MerchantID != "m1" {
		t.Fatalf("tenant must come from the claims: %+v %v", got, err)
	}
}

func TestPlatformUserHasNoTenant(t *testing.T) {
	u, repo, _ := newTenantUsecase(t, "ACTIVE")
	if _, err := u.GetMerchantInfo(context.Background(), util.AccessClaims{UserID: "root", Role: "superadmin"}); !errors.Is(err, util.ErrForbidden) {
		t.Fatalf("platform users have no merchant: %v", err)
	}
	if len(repo.tenantSeen) != 0 {
		t.Fatal("repository must not be reached")
	}
}

func TestTenantRefusedWhenMerchantNoLongerAllowed(t *testing.T) {
	// Access token masih berlaku, tetapi merchant sudah ditangguhkan atau dinonaktifkan.
	for name, mutate := range map[string]func(a *fakeAuthRepo){
		"suspended": func(a *fakeAuthRepo) { m := a.merchants["m1"]; m.Status = "SUSPENDED"; a.merchants["m1"] = m },
		"inactive":  func(a *fakeAuthRepo) { m := a.merchants["m1"]; m.IsActive = false; a.merchants["m1"] = m },
		"deleted":   func(a *fakeAuthRepo) { delete(a.merchants, "m1") },
	} {
		u, repo, authRepo := newTenantUsecase(t, "ACTIVE")
		mutate(authRepo)
		_, err := u.GetMerchantInfo(context.Background(), util.AccessClaims{UserID: "a", MerchantID: "m1", Role: "owner"})
		if !errors.Is(err, util.ErrMerchantSuspended) || len(repo.tenantSeen) != 0 {
			t.Errorf("%s: want ErrMerchantSuspended before touching data, got %v", name, err)
		}
	}
}
