package usecase

import (
	"context"

	"github.com/fatedavi/be-saas-pos/internal/entity"
	"github.com/fatedavi/be-saas-pos/util"
)

// withTenant adalah satu-satunya pintu masuk ke data merchant di usecase. Tenant diambil dari klaim token
// (bukan dari input), harus ada (user platform ditolak), dan merchant-nya harus masih boleh login menurut
// master status. Pengecekan ini dilakukan di setiap request, jadi merchant yang baru dinonaktifkan langsung
// ditolak walau access token-nya belum kedaluwarsa.
func (u usecase) withTenant(ctx context.Context, actor util.AccessClaims) (context.Context, error) {
	if actor.MerchantID == "" {
		return ctx, util.ErrForbidden
	}
	if _, err := u.activeMerchant(ctx, entity.User{MerchantID: actor.MerchantID}); err != nil {
		return ctx, err
	}
	return util.WithTenant(ctx, actor.MerchantID), nil
}

// GetMerchantInfo mengembalikan identitas merchant milik user yang login.
func (u usecase) GetMerchantInfo(ctx context.Context, actor util.AccessClaims) (entity.TenantMerchant, error) {
	ctx, err := u.withTenant(ctx, actor)
	if err != nil {
		return entity.TenantMerchant{}, err
	}
	return u.merchants.GetTenantMerchant(ctx)
}
