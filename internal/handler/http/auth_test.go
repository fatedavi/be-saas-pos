package http_handler

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/fatedavi/be-saas-pos/internal/entity"
	"github.com/fatedavi/be-saas-pos/util"
)

// fakeUsecase menanam Usecase (nil) sehingga method yang tidak dipakai test akan panic bila terpanggil.
type fakeUsecase struct {
	Usecase
	loginFn   func(entity.LoginReq) (entity.AuthSession, error)
	refreshFn func(string) (entity.AuthSession, error)
	logoutFn  func(userID, token string) error

	createMerchantFn func(actor util.AccessClaims, req entity.CreateMerchantReq) (entity.CreateMerchantResult, error)
	listMerchantsFn  func(req entity.ListMerchantsReq) (entity.PlatformMerchantPage, error)
	getMerchantFn    func(id string) (entity.PlatformMerchant, error)
	updateMerchantFn func(id string, req entity.UpdateMerchantReq) (entity.PlatformMerchant, error)
	deactivateFn     func(id string) error
	changePwFn       func(actor util.AccessClaims, req entity.ChangePasswordReq) (entity.AuthSession, error)
	statusesFn       func() (entity.MerchantStatusList, error)
	merchantInfoFn   func(actor util.AccessClaims) (entity.TenantMerchant, error)
	auditFn          func(tenant bool, actor util.AccessClaims, req entity.ListAuditLogsReq) (entity.AuditLogPage, error)
}

func (f fakeUsecase) ListAuditLogs(_ context.Context, a util.AccessClaims, r entity.ListAuditLogsReq) (entity.AuditLogPage, error) {
	return f.auditFn(false, a, r)
}
func (f fakeUsecase) ListTenantAuditLogs(_ context.Context, a util.AccessClaims, r entity.ListAuditLogsReq) (entity.AuditLogPage, error) {
	return f.auditFn(true, a, r)
}

func (f fakeUsecase) GetMerchantInfo(_ context.Context, a util.AccessClaims) (entity.TenantMerchant, error) {
	return f.merchantInfoFn(a)
}

func (f fakeUsecase) ChangePassword(_ context.Context, a util.AccessClaims, r entity.ChangePasswordReq, _ entity.ClientMeta) (entity.AuthSession, error) {
	return f.changePwFn(a, r)
}
func (f fakeUsecase) ListMerchantStatuses(context.Context, util.AccessClaims) (entity.MerchantStatusList, error) {
	return f.statusesFn()
}

func (f fakeUsecase) CreateMerchant(_ context.Context, a util.AccessClaims, r entity.CreateMerchantReq) (entity.CreateMerchantResult, error) {
	return f.createMerchantFn(a, r)
}
func (f fakeUsecase) ListMerchants(_ context.Context, _ util.AccessClaims, r entity.ListMerchantsReq) (entity.PlatformMerchantPage, error) {
	return f.listMerchantsFn(r)
}
func (f fakeUsecase) GetMerchant(_ context.Context, _ util.AccessClaims, id string) (entity.PlatformMerchant, error) {
	return f.getMerchantFn(id)
}
func (f fakeUsecase) UpdateMerchant(_ context.Context, _ util.AccessClaims, id string, r entity.UpdateMerchantReq) (entity.PlatformMerchant, error) {
	return f.updateMerchantFn(id, r)
}
func (f fakeUsecase) DeactivateMerchant(_ context.Context, _ util.AccessClaims, id string) error {
	return f.deactivateFn(id)
}

func (f fakeUsecase) Login(_ context.Context, r entity.LoginReq) (entity.AuthSession, error) {
	return f.loginFn(r)
}
func (f fakeUsecase) Refresh(_ context.Context, t string, _ entity.ClientMeta) (entity.AuthSession, error) {
	return f.refreshFn(t)
}
func (f fakeUsecase) Logout(_ context.Context, u, t string) error { return f.logoutFn(u, t) }
func (f fakeUsecase) ParseAccessToken(token string) (util.AccessClaims, error) {
	switch token {
	case "good":
		return util.AccessClaims{UserID: "u1"}, nil
	case "admin":
		return util.AccessClaims{UserID: "root", Role: "superadmin"}, nil
	case "mustchange":
		return util.AccessClaims{UserID: "u1", MerchantID: "m1", Role: "owner", MustChangePassword: true}, nil
	case "cashier":
		return util.AccessClaims{UserID: "u9", MerchantID: "m1", Role: "cashier"}, nil
	case "owner-a":
		return util.AccessClaims{UserID: "ua", MerchantID: "merchant-a", Role: "owner"}, nil
	case "owner-b":
		return util.AccessClaims{UserID: "ub", MerchantID: "merchant-b", Role: "owner"}, nil
	case "orphan-owner": // klaim tidak lazim: role merchant tanpa merchantId
		return util.AccessClaims{UserID: "uz", Role: "owner"}, nil
	}
	return util.AccessClaims{}, util.ErrUnauthenticated
}

func newMux(uc Usecase) *http.ServeMux {
	mux := http.NewServeMux()
	NewHandler(uc, true).RegisterRoutes(mux)
	return mux
}

func do(mux *http.ServeMux, method, path, body string, hdr map[string]string, cookies ...*http.Cookie) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	for _, c := range cookies {
		req.AddCookie(c)
	}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

type env struct {
	Status  string          `json:"status"`
	Code    string          `json:"code"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data"`
}

func decode(t *testing.T, rec *httptest.ResponseRecorder) env {
	t.Helper()
	var e env
	if err := json.Unmarshal(rec.Body.Bytes(), &e); err != nil {
		t.Fatalf("response is not the envelope: %v\n%s", err, rec.Body.String())
	}
	if e.Status == "" || e.Code == "" || e.Message == "" || e.Data == nil {
		t.Fatalf("envelope must have status, code, message and data: %s", rec.Body.String())
	}
	return e
}

func refreshCookie(rec *httptest.ResponseRecorder) *http.Cookie {
	for _, c := range rec.Result().Cookies() {
		if c.Name == "refresh_token" {
			return c
		}
	}
	return nil
}

func TestLoginSuccessEnvelopeAndCookie(t *testing.T) {
	exp := time.Now().Add(24 * time.Hour)
	mux := newMux(fakeUsecase{loginFn: func(r entity.LoginReq) (entity.AuthSession, error) {
		if r.Email != "a@b.id" || r.Password != "pw" || r.UserAgent != "ua-test" || r.IPAddress == "" {
			t.Errorf("unexpected request: %+v", r)
		}
		return entity.AuthSession{AccessToken: "jwt", TokenType: "Bearer", ExpiresIn: 900, RefreshToken: "refresh-secret", RefreshExpiresAt: exp,
			Menus: []entity.Menu{}, Outlets: []entity.OutletInfo{}}, nil
	}})
	rec := do(mux, "POST", "/api/v1/auth/login", `{"email":"a@b.id","password":"pw"}`, map[string]string{"User-Agent": "ua-test"})

	if rec.Code != 200 {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
	e := decode(t, rec)
	if e.Status != "success" || e.Code != "AUTH-000" {
		t.Fatalf("unexpected envelope: %+v", e)
	}
	if strings.Contains(rec.Body.String(), "refresh-secret") || strings.Contains(rec.Body.String(), "refreshToken") {
		t.Fatal("refresh token must never be in the response body")
	}
	var data map[string]any
	_ = json.Unmarshal(e.Data, &data)
	if data["accessToken"] != "jwt" || data["tokenType"] != "Bearer" {
		t.Fatalf("data wrong: %v", data)
	}
	c := refreshCookie(rec)
	if c == nil || c.Value != "refresh-secret" || !c.HttpOnly || !c.Secure || c.SameSite != http.SameSiteStrictMode || c.Path != "/api/v1/auth" {
		t.Fatalf("refresh cookie wrong: %+v", c)
	}
	if rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("auth responses must not be cacheable")
	}
}

func TestLoginErrors(t *testing.T) {
	cases := []struct {
		name   string
		err    error
		status int
		code   string
	}{
		{"invalid credentials", util.ErrInvalidCredentials, 401, "AUTH-001"},
		{"merchant suspended", util.ErrMerchantSuspended, 403, "AUTH-003"},
		{"validation", &util.ValidationError{Errors: []util.FieldError{{Field: "email", Message: "must not be empty"}}}, 422, "GEN-006"},
		{"locked", &util.LockedError{RetryAfter: 90 * time.Second}, 429, "AUTH-005"},
		{"unexpected", context.DeadlineExceeded, 500, "GEN-008"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			mux := newMux(fakeUsecase{loginFn: func(entity.LoginReq) (entity.AuthSession, error) { return entity.AuthSession{}, c.err }})
			rec := do(mux, "POST", "/api/v1/auth/login", `{"email":"a@b.id","password":"pw"}`, nil)
			if rec.Code != c.status {
				t.Fatalf("status %d, want %d", rec.Code, c.status)
			}
			e := decode(t, rec)
			if e.Status != "error" || e.Code != c.code {
				t.Fatalf("envelope %+v, want code %s", e, c.code)
			}
			if refreshCookie(rec) != nil {
				t.Fatal("failed login must not set a cookie")
			}
			if strings.Contains(rec.Body.String(), "deadline") {
				t.Fatal("internal error details must not leak")
			}
			if c.code == "AUTH-005" && rec.Header().Get("Retry-After") != "90" {
				t.Fatalf("Retry-After = %q", rec.Header().Get("Retry-After"))
			}
		})
	}
}

func TestLoginValidationDataShape(t *testing.T) {
	mux := newMux(fakeUsecase{loginFn: func(entity.LoginReq) (entity.AuthSession, error) {
		return entity.AuthSession{}, &util.ValidationError{Errors: []util.FieldError{{Field: "email", Message: "must not be empty"}}}
	}})
	e := decode(t, do(mux, "POST", "/api/v1/auth/login", `{}`, nil))
	if string(e.Data) != `{"errors":[{"field":"email","message":"must not be empty"}]}` {
		t.Fatalf("data = %s", e.Data)
	}
}

func TestLoginRejectsBadBodies(t *testing.T) {
	mux := newMux(fakeUsecase{loginFn: func(entity.LoginReq) (entity.AuthSession, error) {
		t.Error("usecase must not be called for a bad body")
		return entity.AuthSession{}, nil
	}})
	for name, body := range map[string]string{
		"broken json":   `{"email":`,
		"unknown field": `{"email":"a@b.id","password":"pw","role":"admin"}`,
		"two objects":   `{"email":"a@b.id","password":"pw"}{"x":1}`,
		"empty":         ``,
		"too large":     `{"email":"` + strings.Repeat("a", 2<<20) + `"}`,
	} {
		rec := do(mux, "POST", "/api/v1/auth/login", body, nil)
		if rec.Code != 400 || decode(t, rec).Code != "GEN-001" {
			t.Errorf("%s: status %d body %s", name, rec.Code, rec.Body)
		}
	}
}

func TestRefreshUsesCookieAndRotates(t *testing.T) {
	mux := newMux(fakeUsecase{refreshFn: func(tok string) (entity.AuthSession, error) {
		if tok != "old-token" {
			return entity.AuthSession{}, util.ErrRefreshInvalid
		}
		return entity.AuthSession{AccessToken: "jwt2", RefreshToken: "new-token", RefreshExpiresAt: time.Now().Add(time.Hour)}, nil
	}})
	rec := do(mux, "POST", "/api/v1/auth/refresh", "", nil, &http.Cookie{Name: "refresh_token", Value: "old-token"})
	if rec.Code != 200 || refreshCookie(rec).Value != "new-token" {
		t.Fatalf("status %d cookie %+v", rec.Code, refreshCookie(rec))
	}

	// Tanpa cookie atau token salah: 401 AUTH-002 dan cookie dihapus.
	for _, c := range []*http.Cookie{nil, {Name: "refresh_token", Value: "bad"}} {
		var cookies []*http.Cookie
		if c != nil {
			cookies = append(cookies, c)
		}
		rec = do(mux, "POST", "/api/v1/auth/refresh", "", nil, cookies...)
		if rec.Code != 401 || decode(t, rec).Code != "AUTH-002" {
			t.Fatalf("status %d body %s", rec.Code, rec.Body)
		}
		if cc := refreshCookie(rec); cc == nil || cc.MaxAge >= 0 || cc.Value != "" {
			t.Fatalf("invalid refresh must clear the cookie: %+v", cc)
		}
	}
}

func TestLogoutRequiresValidAccessToken(t *testing.T) {
	called := false
	mux := newMux(fakeUsecase{logoutFn: func(string, string) error { called = true; return nil }})
	for name, hdr := range map[string]map[string]string{
		"no header":    nil,
		"wrong scheme": {"Authorization": "Basic good"},
		"bad token":    {"Authorization": "Bearer nope"},
		"empty bearer": {"Authorization": "Bearer "},
	} {
		rec := do(mux, "POST", "/api/v1/auth/logout", "", hdr)
		if rec.Code != 401 || decode(t, rec).Code != "GEN-002" {
			t.Errorf("%s: status %d body %s", name, rec.Code, rec.Body)
		}
	}
	if called {
		t.Fatal("usecase must not run without a valid access token")
	}
}

func TestLogoutRevokesAndClearsCookie(t *testing.T) {
	var gotUser, gotToken string
	mux := newMux(fakeUsecase{logoutFn: func(u, tok string) error { gotUser, gotToken = u, tok; return nil }})
	rec := do(mux, "POST", "/api/v1/auth/logout", "", map[string]string{"Authorization": "bearer good"},
		&http.Cookie{Name: "refresh_token", Value: "tok"})
	if rec.Code != 200 {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
	e := decode(t, rec)
	if e.Code != "AUTH-000" || string(e.Data) != "null" {
		t.Fatalf("envelope %+v", e)
	}
	if gotUser != "u1" || gotToken != "tok" {
		t.Fatalf("usecase got user=%q token=%q", gotUser, gotToken)
	}
	if c := refreshCookie(rec); c == nil || c.MaxAge >= 0 {
		t.Fatalf("cookie must be cleared: %+v", c)
	}
}
