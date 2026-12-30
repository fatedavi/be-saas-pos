package http_handler

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/fatedavi/be-saas-pos/internal/entity"
	"github.com/fatedavi/be-saas-pos/util"
)

const merchantID = "7c9e6679-7425-40de-944b-e07fc1f90ae7"

var adminAuth = map[string]string{"Authorization": "Bearer admin"}

func TestPlatformEndpointsRequireSuperadmin(t *testing.T) {
	// fakeUsecase kosong: bila usecase terpanggil, test akan panic.
	mux := newMux(fakeUsecase{})
	routes := []struct{ method, path string }{
		{"POST", "/api/v1/platform/merchants"},
		{"GET", "/api/v1/platform/merchants"},
		{"GET", "/api/v1/platform/merchants/" + merchantID},
		{"PUT", "/api/v1/platform/merchants/" + merchantID},
		{"DELETE", "/api/v1/platform/merchants/" + merchantID},
	}
	for _, rt := range routes {
		// Tanpa token: 401. Dengan token cashier: 403.
		rec := do(mux, rt.method, rt.path, `{}`, nil)
		if rec.Code != 401 || decode(t, rec).Code != "GEN-002" {
			t.Errorf("%s %s without token: %d %s", rt.method, rt.path, rec.Code, rec.Body)
		}
		rec = do(mux, rt.method, rt.path, `{}`, map[string]string{"Authorization": "Bearer cashier"})
		if rec.Code != 403 || decode(t, rec).Code != "GEN-003" {
			t.Errorf("%s %s as cashier: %d %s", rt.method, rt.path, rec.Code, rec.Body)
		}
	}
}

func TestCreateMerchantResponses(t *testing.T) {
	body := `{"name":"Kopi","slug":"kopi-a","planId":1,"owner":{"name":"A","email":"a@kopi.test"}}`
	cases := []struct {
		name   string
		err    error
		status int
		code   string
	}{
		{"slug exists", util.ErrSlugExists, 409, "PLT-001"},
		{"email exists", util.ErrEmailExists, 409, "USR-001"},
		{"validation", &util.ValidationError{Errors: []util.FieldError{{Field: "slug", Message: "must be lowercase"}}}, 422, "GEN-006"},
	}
	for _, c := range cases {
		mux := newMux(fakeUsecase{createMerchantFn: func(util.AccessClaims, entity.CreateMerchantReq) (entity.CreateMerchantResult, error) {
			return entity.CreateMerchantResult{}, c.err
		}})
		rec := do(mux, "POST", "/api/v1/platform/merchants", body, adminAuth)
		if rec.Code != c.status || decode(t, rec).Code != c.code {
			t.Errorf("%s: %d %s", c.name, rec.Code, rec.Body)
		}
	}

	mux := newMux(fakeUsecase{createMerchantFn: func(a util.AccessClaims, r entity.CreateMerchantReq) (entity.CreateMerchantResult, error) {
		if a.UserID != "root" || r.Slug != "kopi-a" || r.PlanID != 1 || r.Owner.Email != "a@kopi.test" {
			t.Errorf("unexpected input: %+v %+v", a, r)
		}
		return entity.CreateMerchantResult{Merchant: entity.PlatformMerchant{MerchantID: merchantID, Slug: "kopi-a"}, InitialPassword: "Abcd2345Efgh6789", MustChangePassword: true}, nil
	}})
	rec := do(mux, "POST", "/api/v1/platform/merchants", body, adminAuth)
	e := decode(t, rec)
	if rec.Code != 201 || e.Status != "success" || e.Code != "PLT-000" {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	var data map[string]any
	_ = json.Unmarshal(e.Data, &data)
	if data["initialPassword"] != "Abcd2345Efgh6789" || data["mustChangePassword"] != true {
		t.Fatalf("data: %v", data)
	}
	if rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("a response carrying a password must not be cacheable")
	}
}

func TestCreateMerchantRejectsUnknownFields(t *testing.T) {
	mux := newMux(fakeUsecase{createMerchantFn: func(util.AccessClaims, entity.CreateMerchantReq) (entity.CreateMerchantResult, error) {
		t.Error("usecase must not run")
		return entity.CreateMerchantResult{}, nil
	}})
	// isActive tidak dikenal pada create; planName bukan input.
	for _, body := range []string{`{"name":"x","isActive":false}`, `{"planName":"free"}`, `{`} {
		rec := do(mux, "POST", "/api/v1/platform/merchants", body, adminAuth)
		if rec.Code != 400 || decode(t, rec).Code != "GEN-001" {
			t.Errorf("%s: %d %s", body, rec.Code, rec.Body)
		}
	}
}

func TestListMerchantsParsesQuery(t *testing.T) {
	var got entity.ListMerchantsReq
	mux := newMux(fakeUsecase{listMerchantsFn: func(r entity.ListMerchantsReq) (entity.PlatformMerchantPage, error) {
		got = r
		return entity.PlatformMerchantPage{Items: []entity.PlatformMerchant{}, Pagination: entity.Pagination{Page: 2, PerPage: 5}}, nil
	}})
	rec := do(mux, "GET", "/api/v1/platform/merchants?search=kopi&status=active&planId=3&isActive=false&sort=name&page=2&perPage=5", "", adminAuth)
	if rec.Code != 200 {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if got.Search != "kopi" || got.Status != "active" || got.PlanID == nil || *got.PlanID != 3 ||
		got.IsActive == nil || *got.IsActive || got.Sort != "name" || got.Page != 2 || got.PerPage != 5 {
		t.Fatalf("parsed: %+v", got)
	}
	if !strings.Contains(rec.Body.String(), `"items":[]`) {
		t.Fatalf("empty list must be [] not null: %s", rec.Body)
	}

	for _, q := range []string{"page=abc", "perPage=x", "planId=y", "isActive=maybe", "includeInactive=maybe"} {
		rec := do(mux, "GET", "/api/v1/platform/merchants?"+q, "", adminAuth)
		if rec.Code != 422 || decode(t, rec).Code != "GEN-006" {
			t.Errorf("%s: %d %s", q, rec.Code, rec.Body)
		}
	}
}

func TestListMerchantsIncludeInactive(t *testing.T) {
	var got entity.ListMerchantsReq
	mux := newMux(fakeUsecase{listMerchantsFn: func(r entity.ListMerchantsReq) (entity.PlatformMerchantPage, error) {
		got = r
		return entity.PlatformMerchantPage{Items: []entity.PlatformMerchant{}}, nil
	}})
	do(mux, "GET", "/api/v1/platform/merchants", "", adminAuth)
	if got.IncludeInactive {
		t.Fatal("inactive rows must be hidden by default (soft delete)")
	}
	do(mux, "GET", "/api/v1/platform/merchants?includeInactive=true", "", adminAuth)
	if !got.IncludeInactive {
		t.Fatal("includeInactive=true must be passed through")
	}
}

func TestMerchantByIDEndpoints(t *testing.T) {
	notFound := func(string) (entity.PlatformMerchant, error) {
		return entity.PlatformMerchant{}, util.ErrResourceNotFound
	}
	mux := newMux(fakeUsecase{
		getMerchantFn:    notFound,
		updateMerchantFn: func(id string, r entity.UpdateMerchantReq) (entity.PlatformMerchant, error) { return notFound(id) },
		deactivateFn:     func(id string) error { return util.ErrResourceNotFound },
	})
	for _, m := range []string{"GET", "PUT", "DELETE"} {
		rec := do(mux, m, "/api/v1/platform/merchants/"+merchantID, `{}`, adminAuth)
		if rec.Code != 404 || decode(t, rec).Code != "GEN-004" {
			t.Errorf("%s: %d %s", m, rec.Code, rec.Body)
		}
	}

	var deactivated string
	mux = newMux(fakeUsecase{deactivateFn: func(id string) error { deactivated = id; return nil }})
	rec := do(mux, "DELETE", "/api/v1/platform/merchants/"+merchantID, "", adminAuth)
	e := decode(t, rec)
	if rec.Code != 200 || e.Code != "PLT-000" || string(e.Data) != "null" || deactivated != merchantID {
		t.Fatalf("%d %s (id=%q)", rec.Code, rec.Body, deactivated)
	}

	// Slug pada PUT diteruskan ke usecase (yang menolak perubahannya); field tak dikenal ditolak.
	var upd entity.UpdateMerchantReq
	mux = newMux(fakeUsecase{updateMerchantFn: func(id string, r entity.UpdateMerchantReq) (entity.PlatformMerchant, error) {
		upd = r
		return entity.PlatformMerchant{MerchantID: id}, nil
	}})
	rec = do(mux, "PUT", "/api/v1/platform/merchants/"+merchantID, `{"name":"Baru","queuePrefix":"","isActive":true}`, adminAuth)
	if rec.Code != 200 || upd.Name == nil || *upd.Name != "Baru" || upd.QueuePrefix == nil || *upd.QueuePrefix != "" || upd.IsActive == nil || !*upd.IsActive {
		t.Fatalf("%d %s %+v", rec.Code, rec.Body, upd)
	}
	rec = do(mux, "PUT", "/api/v1/platform/merchants/"+merchantID, `{"planId":2}`, adminAuth)
	if rec.Code != 400 {
		t.Fatalf("planId is not editable here: %d %s", rec.Code, rec.Body)
	}
}

func TestMustChangePasswordBlocksEverythingExceptChangeAndLogout(t *testing.T) {
	hdr := map[string]string{"Authorization": "Bearer mustchange"}
	called := false
	mux := newMux(fakeUsecase{
		logoutFn: func(string, string) error { called = true; return nil },
		changePwFn: func(util.AccessClaims, entity.ChangePasswordReq) (entity.AuthSession, error) {
			called = true
			return entity.AuthSession{}, nil
		},
	})

	// Semua endpoint yang dilindungi (termasuk milik superadmin) menjawab 403 AUTH-006 sebelum usecase jalan.
	for _, rt := range []struct{ method, path string }{
		{"GET", "/api/v1/platform/merchants"},
		{"POST", "/api/v1/platform/merchants"},
		{"GET", "/api/v1/platform/merchant-statuses"},
		{"DELETE", "/api/v1/platform/merchants/" + merchantID},
	} {
		called = false
		rec := do(mux, rt.method, rt.path, `{}`, hdr)
		e := decode(t, rec)
		if rec.Code != 403 || e.Code != "AUTH-006" || called {
			t.Errorf("%s %s: %d %s", rt.method, rt.path, rec.Code, rec.Body)
		}
	}

	// change-password dan logout tetap boleh.
	rec := do(mux, "POST", "/api/v1/auth/logout", "", hdr)
	if rec.Code != 200 {
		t.Errorf("logout must stay allowed: %d %s", rec.Code, rec.Body)
	}
	body := `{"currentPassword":"a","newPassword":"b","newPasswordConfirmation":"b"}`
	rec = do(mux, "POST", "/api/v1/auth/change-password", body, hdr)
	if rec.Code != 200 {
		t.Errorf("change-password must stay allowed: %d %s", rec.Code, rec.Body)
	}
}

func TestChangePasswordEndpoint(t *testing.T) {
	var got entity.ChangePasswordReq
	var actor util.AccessClaims
	exp := time.Now().Add(24 * time.Hour)
	mux := newMux(fakeUsecase{changePwFn: func(a util.AccessClaims, r entity.ChangePasswordReq) (entity.AuthSession, error) {
		actor, got = a, r
		return entity.AuthSession{AccessToken: "jwt-baru", TokenType: "Bearer", ExpiresIn: 900, RefreshToken: "refresh-baru", RefreshExpiresAt: exp,
			Menus: []entity.Menu{}, Outlets: []entity.OutletInfo{}}, nil
	}})
	body := `{"currentPassword":"lama","newPassword":"baru-baru-baru","newPasswordConfirmation":"baru-baru-baru"}`

	if rec := do(mux, "POST", "/api/v1/auth/change-password", body, nil); rec.Code != 401 {
		t.Fatalf("needs a token: %d", rec.Code)
	}
	rec := do(mux, "POST", "/api/v1/auth/change-password", body, map[string]string{"Authorization": "Bearer good"})
	e := decode(t, rec)
	if rec.Code != 200 || e.Code != "AUTH-000" || actor.UserID != "u1" || got.NewPassword != "baru-baru-baru" {
		t.Fatalf("%d %s actor=%+v got=%+v", rec.Code, rec.Body, actor, got)
	}
	var data map[string]any
	_ = json.Unmarshal(e.Data, &data)
	if data["accessToken"] != "jwt-baru" {
		t.Fatalf("new session expected in data: %v", data)
	}
	if c := refreshCookie(rec); c == nil || c.Value != "refresh-baru" || !c.HttpOnly {
		t.Fatalf("new refresh cookie expected: %+v", c)
	}
	if strings.Contains(rec.Body.String(), "lama") || strings.Contains(rec.Body.String(), "refresh-baru") {
		t.Fatal("passwords and refresh token must never be echoed in the body")
	}

	// Error: validasi, terkunci, bentuk body.
	for name, c := range map[string]struct {
		err    error
		status int
		code   string
	}{
		"validation": {&util.ValidationError{Errors: []util.FieldError{{Field: "currentPassword", Message: "is incorrect"}}}, 422, "GEN-006"},
		"locked":     {&util.LockedError{RetryAfter: time.Minute}, 429, "AUTH-005"},
	} {
		m := newMux(fakeUsecase{changePwFn: func(util.AccessClaims, entity.ChangePasswordReq) (entity.AuthSession, error) {
			return entity.AuthSession{}, c.err
		}})
		rec := do(m, "POST", "/api/v1/auth/change-password", body, map[string]string{"Authorization": "Bearer good"})
		if rec.Code != c.status || decode(t, rec).Code != c.code || refreshCookie(rec) != nil {
			t.Errorf("%s: %d %s", name, rec.Code, rec.Body)
		}
	}
	rec = do(mux, "POST", "/api/v1/auth/change-password", `{"newPassword":"x","role":"admin"}`, map[string]string{"Authorization": "Bearer good"})
	if rec.Code != 400 {
		t.Fatalf("unknown field: %d", rec.Code)
	}
}

func TestMerchantStatusesEndpoint(t *testing.T) {
	mux := newMux(fakeUsecase{statusesFn: func() (entity.MerchantStatusList, error) {
		return entity.MerchantStatusList{Items: []entity.MerchantStatus{{StatusCode: "TRIAL", Name: "Percobaan", AllowLogin: true, ShowPublic: true, SelectableOnCreate: true, SortOrder: 1}}}, nil
	}})
	rec := do(mux, "GET", "/api/v1/platform/merchant-statuses", "", adminAuth)
	e := decode(t, rec)
	if rec.Code != 200 || e.Code != "PLT-000" || !strings.Contains(string(e.Data), `"statusCode":"TRIAL"`) || !strings.Contains(string(e.Data), `"allowLogin":true`) {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if rec := do(mux, "GET", "/api/v1/platform/merchant-statuses", "", map[string]string{"Authorization": "Bearer cashier"}); rec.Code != 403 {
		t.Fatalf("only superadmin: %d", rec.Code)
	}
}
