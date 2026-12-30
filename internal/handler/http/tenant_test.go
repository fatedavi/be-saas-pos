package http_handler

import (
	"strings"
	"testing"

	"github.com/fatedavi/be-saas-pos/internal/entity"
	"github.com/fatedavi/be-saas-pos/util"
)

func infoEcho() fakeUsecase {
	return fakeUsecase{merchantInfoFn: func(a util.AccessClaims) (entity.TenantMerchant, error) {
		return entity.TenantMerchant{MerchantID: a.MerchantID, Name: "Toko " + a.MerchantID, Status: "ACTIVE", StatusName: "Aktif", PlanID: 1, PlanName: "Free"}, nil
	}}
}

func bearer(tok string) map[string]string { return map[string]string{"Authorization": "Bearer " + tok} }

func TestMerchantInfoIsolatedPerTenant(t *testing.T) {
	mux := newMux(infoEcho())
	for tok, want := range map[string]string{"owner-a": "merchant-a", "owner-b": "merchant-b"} {
		rec := do(mux, "GET", "/api/v1/merchant/info", "", bearer(tok))
		e := decode(t, rec)
		if rec.Code != 200 || e.Code != "MRC-000" || !strings.Contains(string(e.Data), `"merchantId":"`+want+`"`) {
			t.Fatalf("%s: %d %s", tok, rec.Code, rec.Body)
		}
	}
	// merchantId dari query, header, atau body tidak dipakai: A tetap hanya melihat A.
	for _, path := range []string{
		"/api/v1/merchant/info?merchantId=merchant-b",
		"/api/v1/merchant/info?merchant_id=merchant-b&merchantId=merchant-b",
	} {
		rec := do(newMux(infoEcho()), "GET", path, "", map[string]string{"Authorization": "Bearer owner-a", "X-Merchant-Id": "merchant-b"})
		if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"merchantId":"merchant-a"`) || strings.Contains(rec.Body.String(), "merchant-b") {
			t.Errorf("%s leaked another tenant: %d %s", path, rec.Code, rec.Body)
		}
	}
}

func TestMerchantInfoAccessRules(t *testing.T) {
	mux := newMux(infoEcho())
	cases := []struct {
		name, token string
		status      int
		code        string
	}{
		{"no token", "", 401, "GEN-002"},
		{"garbage token", "nope", 401, "GEN-002"},
		{"superadmin has no tenant", "admin", 403, "GEN-003"},
		{"merchant role without merchantId", "orphan-owner", 403, "GEN-003"},
		{"role-less user", "good", 403, "GEN-003"},
		{"must change password", "mustchange", 403, "AUTH-006"},
		{"cashier allowed", "cashier", 200, "MRC-000"},
	}
	for _, c := range cases {
		h := map[string]string{}
		if c.token != "" {
			h = bearer(c.token)
		}
		rec := do(mux, "GET", "/api/v1/merchant/info", "", h)
		if rec.Code != c.status || decode(t, rec).Code != c.code {
			t.Errorf("%s: %d %s", c.name, rec.Code, rec.Body)
		}
	}
	// Platform endpoints stay closed to merchant roles.
	for _, tok := range []string{"owner-a", "cashier"} {
		if rec := do(mux, "GET", "/api/v1/platform/merchants", "", bearer(tok)); rec.Code != 403 {
			t.Errorf("%s must not reach platform endpoints: %d", tok, rec.Code)
		}
	}
}
