package usecase

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/fatedavi/be-saas-pos/internal/entity"
	"github.com/fatedavi/be-saas-pos/util"
)

func auditOf(u usecase) *fakeAuditRepo { return u.audit.(*fakeAuditRepo) }

func TestSanitizeDetailDropsSecrets(t *testing.T) {
	got := sanitizeDetail(map[string]any{
		"name": "Kopi", "password": "x", "newPassword": "x", "refreshToken": "x", "passwordHash": "x",
		"cardNumber": "4111", "apiSecret": "x", "pin": "1234",
		"changes": map[string]any{"name": "ok", "accessToken": "x"},
	})
	b, _ := json.Marshal(got)
	for _, bad := range []string{"password", "refreshToken", "passwordHash", "cardNumber", "apiSecret", "pin", "accessToken"} {
		if strings.Contains(string(b), `"`+bad+`"`) {
			t.Errorf("%s must be dropped: %s", bad, b)
		}
	}
	if !strings.Contains(string(b), `"name":"Kopi"`) || !strings.Contains(string(b), `"changes":{"name":"ok"}`) {
		t.Fatalf("harmless keys must stay: %s", b)
	}
	if sanitizeDetail(nil) != nil {
		t.Fatal("nil in, nil out")
	}
}

func TestLoginEventsAreAudited(t *testing.T) {
	u, repo, _ := newTestUsecase(t, "ACTIVE")
	a := auditOf(u)

	if _, err := login(u, testEmail, "salah"); !errors.Is(err, util.ErrInvalidCredentials) {
		t.Fatal(err)
	}
	if _, err := login(u, testEmail, testPassword); err != nil {
		t.Fatal(err)
	}
	if got := a.actions(); len(got) != 2 || got[0] != auditLoginFailed || got[1] != auditLogin {
		t.Fatalf("actions: %v", got)
	}
	e := a.entries[1]
	if e.UserID != "u1" || e.MerchantID != "m1" || e.IPAddress != "10.0.0.1" || e.TargetType != targetUser || e.TargetID != "u1" {
		t.Fatalf("login entry: %+v", e)
	}
	// Unknown email: no user, so nothing to attribute.
	before := len(a.entries)
	_, _ = login(u, "ghost@kopi.test", "x")
	if len(a.entries) != before {
		t.Fatal("unknown email must not be audited (audit_logs.user_id is required)")
	}
	// Lock event on the Nth failure.
	repo.users[testEmail].FailedLoginAttempts = 0
	for i := 0; i < 5; i++ {
		_, _ = login(u, testEmail, "salah")
	}
	acts := a.actions()
	if acts[len(acts)-1] != auditAccountLocked {
		t.Fatalf("last action must be the lock: %v", acts)
	}
	for _, e := range a.entries {
		if b, _ := json.Marshal(e); strings.Contains(string(b), testPassword) || strings.Contains(string(b), "salah") {
			t.Fatalf("passwords must never reach the audit log: %s", b)
		}
	}
}

func TestAuditFailureNeverBreaksTheRequest(t *testing.T) {
	u, _, _ := newTestUsecase(t, "ACTIVE")
	auditOf(u).insertErr = errBoom
	if _, err := login(u, testEmail, testPassword); err != nil {
		t.Fatalf("login must succeed even when the audit write fails: %v", err)
	}
}

func TestLogoutPasswordChangeAndReuseAreAudited(t *testing.T) {
	u, _, _ := newTestUsecase(t, "ACTIVE")
	a := auditOf(u)
	ctx := context.Background()

	s, _ := login(u, testEmail, testPassword)
	claims, _ := u.ParseAccessToken(s.AccessToken)
	if err := u.Logout(ctx, claims.UserID, s.RefreshToken); err != nil {
		t.Fatal(err)
	}
	s2, _ := login(u, testEmail, testPassword)
	claims2, _ := u.ParseAccessToken(s2.AccessToken)
	if _, err := changePw(u, claims2, testPassword, newPassword, newPassword); err != nil {
		t.Fatal(err)
	}
	// Reuse of the (now revoked) refresh token.
	_, _ = u.Refresh(ctx, s2.RefreshToken, entity.ClientMeta{IPAddress: "9.9.9.9"})

	want := []string{auditLogin, auditLogout, auditLogin, auditPasswordChanged, auditRefreshReuse}
	got := a.actions()
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("actions:\n got %v\nwant %v", got, want)
	}
	if last := a.entries[len(a.entries)-1]; last.IPAddress != "9.9.9.9" || last.MerchantID != "m1" || last.UserID != "u1" {
		t.Fatalf("reuse entry: %+v", last)
	}
}

func TestMerchantActionsAreAudited(t *testing.T) {
	u, repo := newMerchantUsecase(t)
	a := auditOf(u)
	ctx := util.WithClientIP(util.WithActor(context.Background(), "root"), "1.2.3.4")

	res, err := u.CreateMerchant(ctx, admin, validCreate())
	if err != nil {
		t.Fatal(err)
	}
	created := a.entries[0]
	if created.Action != auditMerchantCreated || created.UserID != "root" || created.MerchantID != res.Merchant.MerchantID ||
		created.TargetType != targetMerchant || created.IPAddress != "1.2.3.4" || created.Detail["ownerUserId"] != "owner-id" {
		t.Fatalf("created: %+v", created)
	}
	if _, has := created.Detail["initialPassword"]; has {
		t.Fatal("no password in detail")
	}

	// Update: only changed fields, with before and after.
	if _, err := u.UpdateMerchant(ctx, admin, headID, entity.UpdateMerchantReq{Name: ptr("Pusat Baru"), QueuePrefix: ptr("B")}); err != nil {
		t.Fatal(err)
	}
	upd := a.entries[1]
	b, _ := json.Marshal(upd.Detail)
	if upd.Action != auditMerchantUpdated || !strings.Contains(string(b), `"name":{"from":"Pusat","to":"Pusat Baru"}`) ||
		!strings.Contains(string(b), `"queuePrefix":{"from":null,"to":"B"}`) || strings.Contains(string(b), "templateId") {
		t.Fatalf("update entry: %s", b)
	}

	// No change at all => no entry.
	n := len(a.entries)
	_, _ = u.UpdateMerchant(ctx, admin, headID, entity.UpdateMerchantReq{Name: ptr("Pusat Baru")})
	if len(a.entries) != n {
		t.Fatal("a no-op update must not be audited")
	}

	// Deactivate then reactivate; deactivating twice is silent the second time.
	if err := u.DeactivateMerchant(ctx, admin, headID); err != nil {
		t.Fatal(err)
	}
	_ = u.DeactivateMerchant(ctx, admin, headID)
	if _, err := u.UpdateMerchant(ctx, admin, headID, entity.UpdateMerchantReq{IsActive: ptr(true)}); err != nil {
		t.Fatal(err)
	}
	for _, e := range a.entries[n:] {
		if e.Detail != nil {
			t.Fatalf("activation entries without field changes must not carry an empty detail: %+v", e.Detail)
		}
	}
	acts := a.actions()[n:]
	if strings.Join(acts, ",") != auditMerchantDeactived+","+auditMerchantReactived {
		t.Fatalf("actions: %v", acts)
	}
	_ = repo
}

func TestRecordSkipsActionsWithoutActor(t *testing.T) {
	u, _, _ := newTestUsecase(t, "ACTIVE")
	u.record(context.Background(), entity.AuditEntry{Action: "X"})
	if len(auditOf(u).entries) != 0 {
		t.Fatal("no actor, no entry")
	}
	u.record(util.WithActor(context.Background(), "u9"), entity.AuditEntry{Action: "X"})
	if len(auditOf(u).entries) != 1 || auditOf(u).entries[0].UserID != "u9" {
		t.Fatal("actor must come from the context")
	}
}

func TestListAuditLogsValidation(t *testing.T) {
	u, _, _ := newTenantUsecase(t, "ACTIVE")
	a := auditOf(u)
	ctx := context.Background()
	const uuid = "7c9e6679-7425-40de-944b-e07fc1f90ae7"

	cases := map[string]struct {
		req   entity.ListAuditLogsReq
		field string
	}{
		"bad merchant id": {entity.ListAuditLogsReq{MerchantID: "x"}, "merchantId"},
		"bad user id":     {entity.ListAuditLogsReq{UserID: "x"}, "userId"},
		"bad action":      {entity.ListAuditLogsReq{Action: "drop table;"}, "action"},
		"bad target type": {entity.ListAuditLogsReq{TargetType: "a b"}, "targetType"},
		"bad from":        {entity.ListAuditLogsReq{From: "kemarin"}, "from"},
		"bad to":          {entity.ListAuditLogsReq{To: "2026-13-45"}, "to"},
		"from after to":   {entity.ListAuditLogsReq{From: "2026-12-10", To: "2026-12-01"}, "to"},
		"page zero":       {entity.ListAuditLogsReq{Page: -1}, "page"},
		"per page big":    {entity.ListAuditLogsReq{PerPage: 101}, "perPage"},
	}
	for name, c := range cases {
		if _, err := u.ListAuditLogs(ctx, admin, c.req); !fieldsOf(err)[c.field] {
			t.Errorf("%s: want error on %s, got %v", name, c.field, err)
		}
	}

	a.listTotal = 45
	page, err := u.ListAuditLogs(ctx, admin, entity.ListAuditLogsReq{
		MerchantID: uuid, UserID: uuid, Action: " merchant_updated ", From: "2026-12-01", To: "2026-12-31", PerPage: 20, Page: 2,
	})
	if err != nil {
		t.Fatal(err)
	}
	r := a.listReq
	if r.Action != "MERCHANT_UPDATED" || r.FromTime == nil || !r.FromTime.Equal(time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)) ||
		!r.ToTime.Equal(time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("normalized request: %+v", r)
	}
	if page.Items == nil || page.Pagination.Total != 45 || page.Pagination.LastPage != 3 || page.Pagination.Page != 2 {
		t.Fatalf("page: %+v", page)
	}
	// RFC3339 with offset is converted to UTC.
	if _, err := u.ListAuditLogs(ctx, admin, entity.ListAuditLogsReq{From: "2026-12-01T07:00:00+07:00"}); err != nil || a.listReq.FromTime.Hour() != 0 {
		t.Fatalf("rfc3339: %v %+v", err, a.listReq.FromTime)
	}
}

func TestAuditLogAccessControl(t *testing.T) {
	u, _, authRepo := newTenantUsecase(t, "ACTIVE")
	a := auditOf(u)
	ctx := context.Background()
	ownerA := util.AccessClaims{UserID: "u1", MerchantID: "m1", Role: "owner"}

	// Platform endpoint: superadmin only.
	for _, who := range []util.AccessClaims{ownerA, {UserID: "c", MerchantID: "m1", Role: "cashier"}} {
		if _, err := u.ListAuditLogs(ctx, who, entity.ListAuditLogsReq{}); !errors.Is(err, util.ErrForbidden) {
			t.Fatalf("%s must be refused on the platform endpoint: %v", who.Role, err)
		}
	}

	// Tenant endpoint: owner only, and the merchant comes from the token even if the client sends another.
	if _, err := u.ListTenantAuditLogs(ctx, util.AccessClaims{UserID: "c", MerchantID: "m1", Role: "cashier"}, entity.ListAuditLogsReq{}); !errors.Is(err, util.ErrForbidden) {
		t.Fatalf("cashier must be refused: %v", err)
	}
	if _, err := u.ListTenantAuditLogs(ctx, admin, entity.ListAuditLogsReq{}); !errors.Is(err, util.ErrForbidden) {
		t.Fatalf("superadmin has no tenant: %v", err)
	}
	if _, err := u.ListTenantAuditLogs(ctx, ownerA, entity.ListAuditLogsReq{MerchantID: "7c9e6679-7425-40de-944b-e07fc1f90ae7"}); err != nil {
		t.Fatal(err)
	}
	if a.listReq.MerchantID != "m1" {
		t.Fatalf("tenant filter must be forced to the token's merchant, got %q", a.listReq.MerchantID)
	}
	// Suspended merchant is refused even though the token is still valid.
	m := authRepo.merchants["m1"]
	m.Status = "SUSPENDED"
	authRepo.merchants["m1"] = m
	if _, err := u.ListTenantAuditLogs(ctx, ownerA, entity.ListAuditLogsReq{}); !errors.Is(err, util.ErrMerchantSuspended) {
		t.Fatalf("suspended merchant: %v", err)
	}
}
