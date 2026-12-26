package http_handler

import (
	"encoding/json"
	"strings"
	"testing"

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

	for _, q := range []string{"page=abc", "perPage=x", "planId=y", "isActive=maybe"} {
		rec := do(mux, "GET", "/api/v1/platform/merchants?"+q, "", adminAuth)
		if rec.Code != 422 || decode(t, rec).Code != "GEN-006" {
			t.Errorf("%s: %d %s", q, rec.Code, rec.Body)
		}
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
