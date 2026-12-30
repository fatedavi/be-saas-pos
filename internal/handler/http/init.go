package http_handler

import (
	"net/http"
)

type handler struct {
	usecase      Usecase
	cookieSecure bool
}

// NewHandler membuat handler HTTP. cookieSecure mengatur atribut Secure pada
// cookie refresh token (false hanya untuk dev lewat HTTP biasa).
func NewHandler(usecase Usecase, cookieSecure bool) *handler {
	return &handler{
		usecase:      usecase,
		cookieSecure: cookieSecure,
	}
}

// RegisterRoutes maps every endpoint to its handler method.
// Uses Go 1.22+ ServeMux patterns ("METHOD /path/{param}"), e.g.:
//
//	mux.HandleFunc("GET /api/v1/something/{id}", h.GetSomething)
//	mux.HandleFunc("POST /api/v1/something", h.CreateSomething)
func (h *handler) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/v1/auth/login", h.Login)
	mux.HandleFunc("POST /api/v1/auth/refresh", h.Refresh)
	mux.HandleFunc("POST /api/v1/auth/logout", h.requireAuthAllowingPasswordChange(h.Logout))
	mux.HandleFunc("POST /api/v1/auth/change-password", h.requireAuthAllowingPasswordChange(h.ChangePassword))

	// Platform: hanya superadmin.
	mux.HandleFunc("POST /api/v1/platform/merchants", h.requireRole(roleSuperadmin, h.CreateMerchant))
	mux.HandleFunc("GET /api/v1/platform/merchants", h.requireRole(roleSuperadmin, h.ListMerchants))
	mux.HandleFunc("GET /api/v1/platform/merchants/{merchantId}", h.requireRole(roleSuperadmin, h.GetMerchant))
	mux.HandleFunc("PUT /api/v1/platform/merchants/{merchantId}", h.requireRole(roleSuperadmin, h.UpdateMerchant))
	mux.HandleFunc("DELETE /api/v1/platform/merchants/{merchantId}", h.requireRole(roleSuperadmin, h.DeactivateMerchant))
	mux.HandleFunc("GET /api/v1/merchant/info", h.requireTenant(h.GetMerchantInfo))
	mux.HandleFunc("GET /api/v1/platform/audit-logs", h.requireRole(roleSuperadmin, h.ListAuditLogs))
	mux.HandleFunc("GET /api/v1/audit-logs", h.requireTenant(h.ListTenantAuditLogs))
	mux.HandleFunc("GET /api/v1/platform/merchant-statuses", h.requireRole(roleSuperadmin, h.ListMerchantStatuses))
}
