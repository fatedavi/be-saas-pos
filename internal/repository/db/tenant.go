package db

import (
	"context"

	"github.com/fatedavi/be-saas-pos/util"
)

// tenantID mengambil merchant_id tenant dari context. Setiap query data merchant WAJIB memakainya
// untuk filter `merchant_id`; filter tidak pernah dibaca dari input client. Tanpa tenant, query ditolak
// (fail closed) sehingga lupa mengisi context tidak berujung pada data lintas merchant.
func tenantID(ctx context.Context) (string, error) {
	id := util.TenantFrom(ctx)
	if id == "" {
		return "", util.ErrForbidden
	}
	return id, nil
}
