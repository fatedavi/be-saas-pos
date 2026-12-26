package http_handler

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/fatedavi/be-saas-pos/internal/entity"
	"github.com/fatedavi/be-saas-pos/util"
)

const (
	roleSuperadmin    = "superadmin"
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

// requireAuth menolak request tanpa access token yang sah (GEN-002) dan
// menaruh klaimnya di context.
func (h *handler) requireAuth(next http.HandlerFunc) http.HandlerFunc {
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
		next(w, r.WithContext(context.WithValue(r.Context(), ctxKey{}, claims)))
	}
}

// requireRole seperti requireAuth, tetapi juga menolak (403, GEN-003) user dengan role lain.
func (h *handler) requireRole(role string, next http.HandlerFunc) http.HandlerFunc {
	return h.requireAuth(func(w http.ResponseWriter, r *http.Request) {
		if claimsFrom(r).Role != role {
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
