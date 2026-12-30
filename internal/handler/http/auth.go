package http_handler

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/fatedavi/be-saas-pos/internal/entity"
	"github.com/fatedavi/be-saas-pos/util"
)

const (
	roleSuperadmin    = "superadmin"
	roleOwner         = "owner"
	roleCashier       = "cashier"
	refreshCookieName = "refresh_token"
	refreshCookiePath = "/api/v1/auth"
)

type ctxKey struct{}

// Login: POST /api/v1/auth/login
func (h *handler) Login(w http.ResponseWriter, r *http.Request) {
	var req entity.LoginReq
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, err)
		return
	}
	req.UserAgent = r.UserAgent()
	req.IPAddress = clientIP(r)

	session, err := h.usecase.Login(r.Context(), req)
	if err != nil {
		writeError(w, err)
		return
	}
	h.setRefreshCookie(w, session.RefreshToken, session.RefreshExpiresAt)
	writeSuccess(w, http.StatusOK, codeAuthOK, "Login successful", session)
}

// Refresh: POST /api/v1/auth/refresh (memakai cookie refresh_token)
func (h *handler) Refresh(w http.ResponseWriter, r *http.Request) {
	token := ""
	if c, err := r.Cookie(refreshCookieName); err == nil {
		token = c.Value
	}
	session, err := h.usecase.Refresh(r.Context(), token, entity.ClientMeta{
		UserAgent: r.UserAgent(), IPAddress: clientIP(r),
	})
	if err != nil {
		if errors.Is(err, util.ErrRefreshInvalid) {
			h.clearRefreshCookie(w)
		}
		writeError(w, err)
		return
	}
	h.setRefreshCookie(w, session.RefreshToken, session.RefreshExpiresAt)
	writeSuccess(w, http.StatusOK, codeAuthOK, "Session refreshed", session)
}

// Logout: POST /api/v1/auth/logout (butuh access token)
func (h *handler) Logout(w http.ResponseWriter, r *http.Request) {
	claims := claimsFrom(r)
	token := ""
	if c, err := r.Cookie(refreshCookieName); err == nil {
		token = c.Value
	}
	// Cookie selalu dihapus, apa pun hasil pencabutan sesi di server.
	h.clearRefreshCookie(w)
	if err := h.usecase.Logout(r.Context(), claims.UserID, token); err != nil {
		writeError(w, err)
		return
	}
	writeSuccess(w, http.StatusOK, codeAuthOK, "Logout successful", nil)
}

// requireAuth menolak request tanpa access token yang sah (GEN-002) dan menaruh klaimnya
// di context. User yang masih wajib mengganti password sementara ditolak (403 AUTH-006).
func (h *handler) requireAuth(next http.HandlerFunc) http.HandlerFunc {
	return h.authenticate(next, false)
}

// requireAuthAllowingPasswordChange sama seperti requireAuth, tetapi tetap meloloskan user
// yang wajib mengganti password. Hanya untuk change-password dan logout.
func (h *handler) requireAuthAllowingPasswordChange(next http.HandlerFunc) http.HandlerFunc {
	return h.authenticate(next, true)
}

func (h *handler) authenticate(next http.HandlerFunc, allowPasswordChange bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		scheme, token, found := strings.Cut(r.Header.Get("Authorization"), " ")
		if !found || !strings.EqualFold(scheme, "Bearer") || token == "" {
			writeError(w, util.ErrUnauthenticated)
			return
		}
		claims, err := h.usecase.ParseAccessToken(strings.TrimSpace(token))
		if err != nil {
			writeError(w, util.ErrUnauthenticated)
			return
		}
		if claims.MustChangePassword && !allowPasswordChange {
			writeError(w, util.ErrPasswordChangeRequired)
			return
		}
		ctx := util.WithClientIP(util.WithActor(context.WithValue(r.Context(), ctxKey{}, claims), claims.UserID), clientIP(r))
		next(w, r.WithContext(ctx))
	}
}

// ChangePassword: POST /api/v1/auth/change-password
func (h *handler) ChangePassword(w http.ResponseWriter, r *http.Request) {
	var req entity.ChangePasswordReq
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, err)
		return
	}
	session, err := h.usecase.ChangePassword(r.Context(), claimsFrom(r), req, entity.ClientMeta{
		UserAgent: r.UserAgent(), IPAddress: clientIP(r),
	})
	if err != nil {
		writeError(w, err)
		return
	}
	h.setRefreshCookie(w, session.RefreshToken, session.RefreshExpiresAt)
	writeSuccess(w, http.StatusOK, codeAuthOK, "Password changed", session)
}

// requireRole seperti requireAuth, tetapi juga menolak (403, GEN-003) user dengan role lain.
func (h *handler) requireRole(role string, next http.HandlerFunc) http.HandlerFunc {
	return h.requireRoles([]string{role}, next)
}

// requireRoles menolak (403, GEN-003) user yang rolenya tidak ada dalam daftar.
func (h *handler) requireRoles(roles []string, next http.HandlerFunc) http.HandlerFunc {
	return h.requireAuth(func(w http.ResponseWriter, r *http.Request) {
		if !slices.Contains(roles, claimsFrom(r).Role) {
			writeError(w, util.ErrForbidden)
			return
		}
		next(w, r)
	})
}

// requireTenant untuk endpoint data merchant: hanya role merchant (owner, cashier) yang punya
// merchantId di token. merchant_id yang dipakai selalu dari token, tidak pernah dari request.
func (h *handler) requireTenant(next http.HandlerFunc) http.HandlerFunc {
	return h.requireRoles([]string{roleOwner, roleCashier}, func(w http.ResponseWriter, r *http.Request) {
		if claimsFrom(r).MerchantID == "" {
			writeError(w, util.ErrForbidden)
			return
		}
		next(w, r)
	})
}

func claimsFrom(r *http.Request) util.AccessClaims {
	claims, _ := r.Context().Value(ctxKey{}).(util.AccessClaims)
	return claims
}

func (h *handler) setRefreshCookie(w http.ResponseWriter, value string, expires time.Time) {
	http.SetCookie(w, &http.Cookie{
		Name:     refreshCookieName,
		Value:    value,
		Path:     refreshCookiePath,
		Expires:  expires,
		MaxAge:   int(time.Until(expires).Seconds()),
		HttpOnly: true,
		Secure:   h.cookieSecure,
		SameSite: http.SameSiteStrictMode,
	})
}

func (h *handler) clearRefreshCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     refreshCookieName,
		Value:    "",
		Path:     refreshCookiePath,
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   h.cookieSecure,
		SameSite: http.SameSiteStrictMode,
	})
}
