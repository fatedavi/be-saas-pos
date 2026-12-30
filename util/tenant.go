package util

import "context"

type tenantKey struct{}

// WithTenant menaruh merchant_id milik user yang sedang bertindak di context.
// Nilainya HARUS berasal dari access token (klaim), tidak pernah dari body, query, atau path.
func WithTenant(ctx context.Context, merchantID string) context.Context {
	return context.WithValue(ctx, tenantKey{}, merchantID)
}

// TenantFrom mengembalikan merchant_id tenant, atau "" bila tidak ada (user platform).
func TenantFrom(ctx context.Context) string {
	id, _ := ctx.Value(tenantKey{}).(string)
	return id
}
