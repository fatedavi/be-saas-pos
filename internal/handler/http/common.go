package http_handler

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"math"
	"net"
	"net/http"
	"strconv"

	"github.com/fatedavi/be-saas-pos/internal/entity"
	"github.com/fatedavi/be-saas-pos/util"
)

// Usecase is everything the HTTP handler needs from the business layer.
// Add one method per endpoint, e.g.:
//
//	GetSomething(ctx context.Context, req entity.GetSomethingReq) (entity.Something, error)
type Usecase interface {
	Login(ctx context.Context, req entity.LoginReq) (entity.AuthSession, error)
	Refresh(ctx context.Context, refreshToken string, meta entity.ClientMeta) (entity.AuthSession, error)
	Logout(ctx context.Context, userID, refreshToken string) error
	ChangePassword(ctx context.Context, actor util.AccessClaims, req entity.ChangePasswordReq, meta entity.ClientMeta) (entity.AuthSession, error)
	ParseAccessToken(token string) (util.AccessClaims, error)

	// Platform (khusus superadmin).
	CreateMerchant(ctx context.Context, actor util.AccessClaims, req entity.CreateMerchantReq) (entity.CreateMerchantResult, error)
	ListMerchants(ctx context.Context, actor util.AccessClaims, req entity.ListMerchantsReq) (entity.PlatformMerchantPage, error)
	GetMerchant(ctx context.Context, actor util.AccessClaims, merchantID string) (entity.PlatformMerchant, error)
	UpdateMerchant(ctx context.Context, actor util.AccessClaims, merchantID string, req entity.UpdateMerchantReq) (entity.PlatformMerchant, error)
	DeactivateMerchant(ctx context.Context, actor util.AccessClaims, merchantID string) error
	ListMerchantStatuses(ctx context.Context, actor util.AccessClaims) (entity.MerchantStatusList, error)
	GetMerchantInfo(ctx context.Context, actor util.AccessClaims) (entity.TenantMerchant, error)
	ListAuditLogs(ctx context.Context, actor util.AccessClaims, req entity.ListAuditLogsReq) (entity.AuditLogPage, error)
	ListTenantAuditLogs(ctx context.Context, actor util.AccessClaims, req entity.ListAuditLogsReq) (entity.AuditLogPage, error)
}

// Kode response berformat <MODUL>-<NNN>. <MODUL>-000 berarti sukses.
// Katalog lengkap ada di docs/api-endpoints.md bagian 1.4.
const (
	codeAuthOK     = "AUTH-000"
	codeMerchantOK = "MRC-000"
	codeAuditOK    = "AUD-000"
	codePlatformOK = "PLT-000"

	codeBadRequest      = "GEN-001"
	codeUnauthenticated = "GEN-002"
	codeForbidden       = "GEN-003"
	codeNotFound        = "GEN-004"
	codeConflict        = "GEN-005"
	codeValidation      = "GEN-006"
	codeInternal        = "GEN-008"

	codeLoginFailed       = "AUTH-001"
	codeRefreshInvalid    = "AUTH-002"
	codeMerchantSuspended = "AUTH-003"
	codeAccountLocked     = "AUTH-005"
	codeChangeRequired    = "AUTH-006"
	codeSlugExists        = "PLT-001"
	codeEmailExists       = "USR-001"

	maxBodyBytes = 1 << 20
)

// response adalah envelope semua response API.
type response struct {
	Status  string `json:"status"` // "success" atau "error"
	Code    string `json:"code"`
	Message string `json:"message"`
	Data    any    `json:"data"`
}

// writeJSON writes body as JSON with the given status code.
// Response API bersifat privat, jadi tidak boleh di-cache kecuali handler mengatur sendiri.
func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	if w.Header().Get("Cache-Control") == "" {
		w.Header().Set("Cache-Control", "no-store")
	}
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(body); err != nil {
		slog.Error("failed to encode response", "error", err)
	}
}

func writeSuccess(w http.ResponseWriter, status int, code, message string, data any) {
	writeJSON(w, status, response{Status: "success", Code: code, Message: message, Data: data})
}

func writeFailure(w http.ResponseWriter, status int, code, message string, data any) {
	writeJSON(w, status, response{Status: "error", Code: code, Message: message, Data: data})
}

// decodeJSON reads the request body into dst. Body dibatasi 1 MiB, field yang
// tidak dikenal ditolak, dan hanya satu objek JSON yang diterima.
func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) error {
	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return util.ErrInvalidArgument
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return util.ErrInvalidArgument
	}
	return nil
}

// writeError maps sentinel errors from the usecase layer to HTTP status and response code.
// Error tak dikenal dicatat di log dan dijawab generik agar detail internal tidak bocor.
func writeError(w http.ResponseWriter, err error) {
	var validation *util.ValidationError
	var locked *util.LockedError
	switch {
	case errors.As(err, &validation):
		writeFailure(w, http.StatusUnprocessableEntity, codeValidation, "Validation failed",
			map[string]any{"errors": validation.Errors})
	case errors.As(err, &locked):
		w.Header().Set("Retry-After", strconv.Itoa(int(math.Ceil(locked.RetryAfter.Seconds()))))
		writeFailure(w, http.StatusTooManyRequests, codeAccountLocked,
			"Too many failed login attempts, try again later", nil)
	case errors.Is(err, util.ErrInvalidCredentials):
		writeFailure(w, http.StatusUnauthorized, codeLoginFailed, "Invalid email or password", nil)
	case errors.Is(err, util.ErrRefreshInvalid):
		writeFailure(w, http.StatusUnauthorized, codeRefreshInvalid, "Session is no longer valid, please log in again", nil)
	case errors.Is(err, util.ErrMerchantSuspended):
		writeFailure(w, http.StatusForbidden, codeMerchantSuspended, "Merchant is suspended", nil)
	case errors.Is(err, util.ErrForbidden):
		writeFailure(w, http.StatusForbidden, codeForbidden, "You do not have access to this resource", nil)
	case errors.Is(err, util.ErrPasswordChangeRequired):
		writeFailure(w, http.StatusForbidden, codeChangeRequired, "You must change your temporary password first", nil)
	case errors.Is(err, util.ErrSlugExists):
		writeFailure(w, http.StatusConflict, codeSlugExists, "Slug is already in use", nil)
	case errors.Is(err, util.ErrEmailExists):
		writeFailure(w, http.StatusConflict, codeEmailExists, "Email is already registered", nil)
	case errors.Is(err, util.ErrUnauthenticated):
		writeFailure(w, http.StatusUnauthorized, codeUnauthenticated, "Authentication required", nil)
	case errors.Is(err, util.ErrResourceNotFound):
		writeFailure(w, http.StatusNotFound, codeNotFound, "Resource not found", nil)
	case errors.Is(err, util.ErrInvalidArgument):
		writeFailure(w, http.StatusBadRequest, codeBadRequest, "Invalid request", nil)
	case errors.Is(err, util.ErrDuplicateEntry):
		writeFailure(w, http.StatusConflict, codeConflict, "Duplicate entry", nil)
	case errors.Is(err, util.ErrHttpTimeout):
		writeFailure(w, http.StatusGatewayTimeout, codeInternal, "Request timeout", nil)
	case errors.Is(err, util.ErrFeatureUnimplemented):
		writeFailure(w, http.StatusNotImplemented, codeInternal, "Feature is incomplete", nil)
	default:
		slog.Error("request failed", "error", err)
		writeFailure(w, http.StatusInternalServerError, codeInternal, "Internal server error", nil)
	}
}

// clientIP mengambil alamat peer langsung. X-Forwarded-For sengaja tidak dipercaya
// karena bisa dipalsukan klien; atur ulang bila nanti ada reverse proxy tepercaya.
func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}
