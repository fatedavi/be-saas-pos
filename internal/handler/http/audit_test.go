package http_handler

import (
	"strings"
	"testing"
	"time"

	"github.com/fatedavi/be-saas-pos/internal/entity"
	"github.com/fatedavi/be-saas-pos/util"
)

func auditMux(got *entity.ListAuditLogsReq, tenant *bool) fakeUsecase {
	return fakeUsecase{auditFn: func(isTenant bool, a util.AccessClaims, r entity.ListAuditLogsReq) (entity.AuditLogPage, error) {
		*got, *tenant = r, isTenant
		ip, m := "103.10.20.30", "m-1"
		return entity.AuditLogPage{
			Items: []entity.AuditLog{{AuditLogID: "a1", UserID: "u1", UserName: "Ahmad", MerchantID: &m, Action: "MERCHANT_UPDATED",
				IPAddress: &ip, CreatedAt: time.Date(2026, 12, 30, 3, 0, 0, 0, time.UTC), Detail: []byte(`{"changes":{}}`)}},
			Pagination: entity.Pagination{Page: 1, PerPage: 20, Total: 1, LastPage: 1},
		}, nil
	}}
}

func TestPlatformAuditLogsEndpoint(t *testing.T) {
	var got entity.ListAuditLogsReq
	var tenant bool
	mux := newMux(auditMux(&got, &tenant))
	rec := do(mux, "GET", "/api/v1/platform/audit-logs?merchantId=m1&userId=u1&action=merchant_updated&targetType=MERCHANT&targetId=x&from=2026-12-01&to=2026-12-31&page=2&perPage=5", "", adminAuth)
	e := decode(t, rec)
	if rec.Code != 200 || e.Code != "AUD-000" || tenant {
		t.Fatalf("%d %s tenant=%v", rec.Code, rec.Body, tenant)
	}
	if got.MerchantID != "m1" || got.UserID != "u1" || got.Action != "merchant_updated" || got.TargetType != "MERCHANT" ||
		got.TargetID != "x" || got.From != "2026-12-01" || got.To != "2026-12-31" || got.Page != 2 || got.PerPage != 5 {
		t.Fatalf("parsed: %+v", got)
	}
	for _, want := range []string{`"auditLogId":"a1"`, `"userName":"Ahmad"`, `"action":"MERCHANT_UPDATED"`, `"ipAddress":"103.10.20.30"`, `"createdAt":"2026-12-30T03:00:00Z"`} {
		if !strings.Contains(string(e.Data), want) {
			t.Errorf("missing %s in %s", want, e.Data)
		}
	}
	for _, q := range []string{"page=abc", "perPage=x"} {
		if rec := do(mux, "GET", "/api/v1/platform/audit-logs?"+q, "", adminAuth); rec.Code != 422 {
			t.Errorf("%s: %d", q, rec.Code)
		}
	}
	for _, tok := range []string{"owner-a", "cashier"} {
		if rec := do(mux, "GET", "/api/v1/platform/audit-logs", "", bearer(tok)); rec.Code != 403 {
			t.Errorf("%s must be refused on the platform endpoint: %d", tok, rec.Code)
		}
	}
	if rec := do(mux, "GET", "/api/v1/platform/audit-logs", "", nil); rec.Code != 401 {
		t.Errorf("no token: %d", rec.Code)
	}
}

func TestTenantAuditLogsEndpoint(t *testing.T) {
	var got entity.ListAuditLogsReq
	var tenant bool
	mux := newMux(auditMux(&got, &tenant))

	rec := do(mux, "GET", "/api/v1/audit-logs?merchantId=merchant-b&action=AUTH_LOGIN", "", bearer("owner-a"))
	if rec.Code != 200 || !tenant {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if got.MerchantID != "" || got.Action != "AUTH_LOGIN" {
		t.Fatalf("a merchantId sent by the client must be dropped before the usecase: %+v", got)
	}
	// Platform users and token-less requests never reach the usecase.
	for tok, want := range map[string]int{"admin": 403, "orphan-owner": 403, "mustchange": 403} {
		if rec := do(mux, "GET", "/api/v1/audit-logs", "", bearer(tok)); rec.Code != want {
			t.Errorf("%s: %d", tok, rec.Code)
		}
	}
	if rec := do(mux, "GET", "/api/v1/audit-logs", "", nil); rec.Code != 401 {
		t.Errorf("no token: %d", rec.Code)
	}
}

// audit_logs tidak bisa diubah lewat API: hanya GET yang terdaftar.
func TestAuditLogsAreReadOnly(t *testing.T) {
	var got entity.ListAuditLogsReq
	var tenant bool
	mux := newMux(auditMux(&got, &tenant))
	for _, path := range []string{"/api/v1/platform/audit-logs", "/api/v1/platform/audit-logs/a1", "/api/v1/audit-logs", "/api/v1/audit-logs/a1"} {
		for _, method := range []string{"POST", "PUT", "PATCH", "DELETE"} {
			rec := do(mux, method, path, `{"action":"X"}`, adminAuth)
			if rec.Code != 405 && rec.Code != 404 {
				t.Errorf("%s %s must not be routable: %d", method, path, rec.Code)
			}
		}
	}
}
