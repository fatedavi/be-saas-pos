package http_handler

import (
	"net/http"
	"strconv"

	"github.com/fatedavi/be-saas-pos/internal/entity"
	"github.com/fatedavi/be-saas-pos/util"
)

// parseAuditQuery membaca filter dari query string. Nilai teks divalidasi di usecase.
func parseAuditQuery(r *http.Request) (entity.ListAuditLogsReq, error) {
	q := r.URL.Query()
	req := entity.ListAuditLogsReq{
		MerchantID: q.Get("merchantId"), UserID: q.Get("userId"), Action: q.Get("action"),
		TargetType: q.Get("targetType"), TargetID: q.Get("targetId"), From: q.Get("from"), To: q.Get("to"),
	}
	var errs []util.FieldError
	for name, dst := range map[string]*int{"page": &req.Page, "perPage": &req.PerPage} {
		if v := q.Get(name); v != "" {
			n, err := strconv.Atoi(v)
			if err != nil {
				errs = append(errs, util.FieldError{Field: name, Message: "must be a number"})
				continue
			}
			*dst = n
		}
	}
	if len(errs) > 0 {
		return req, &util.ValidationError{Errors: errs}
	}
	return req, nil
}

// ListAuditLogs: GET /api/v1/platform/audit-logs (superadmin, semua merchant)
func (h *handler) ListAuditLogs(w http.ResponseWriter, r *http.Request) {
	req, err := parseAuditQuery(r)
	if err != nil {
		writeError(w, err)
		return
	}
	page, err := h.usecase.ListAuditLogs(r.Context(), claimsFrom(r), req)
	if err != nil {
		writeError(w, err)
		return
	}
	writeSuccess(w, http.StatusOK, codeAuditOK, "Audit logs retrieved", page)
}

// ListTenantAuditLogs: GET /api/v1/audit-logs (owner, hanya merchant sendiri; merchantId diabaikan)
func (h *handler) ListTenantAuditLogs(w http.ResponseWriter, r *http.Request) {
	req, err := parseAuditQuery(r)
	if err != nil {
		writeError(w, err)
		return
	}
	req.MerchantID = ""
	page, err := h.usecase.ListTenantAuditLogs(r.Context(), claimsFrom(r), req)
	if err != nil {
		writeError(w, err)
		return
	}
	writeSuccess(w, http.StatusOK, codeAuditOK, "Audit logs retrieved", page)
}
