package usecase

import (
	"context"
	"log/slog"
	"regexp"
	"strings"
	"time"

	"github.com/fatedavi/be-saas-pos/internal/entity"
	"github.com/fatedavi/be-saas-pos/util"
)

// Nama aksi audit. Stabil karena dipakai sebagai filter oleh FE.
const (
	auditLogin             = "AUTH_LOGIN"
	auditLoginFailed       = "AUTH_LOGIN_FAILED"
	auditAccountLocked     = "AUTH_ACCOUNT_LOCKED"
	auditLogout            = "AUTH_LOGOUT"
	auditPasswordChanged   = "AUTH_PASSWORD_CHANGED"
	auditRefreshReuse      = "AUTH_REFRESH_REUSE"
	auditMerchantCreated   = "MERCHANT_CREATED"
	auditMerchantUpdated   = "MERCHANT_UPDATED"
	auditMerchantDeactived = "MERCHANT_DEACTIVATED"
	auditMerchantReactived = "MERCHANT_REACTIVATED"

	targetUser     = "USER"
	targetMerchant = "MERCHANT"
)

// Kunci detail yang mengandung kata ini dibuang: audit log tidak boleh memuat rahasia.
var sensitiveDetailKeys = []string{"password", "token", "secret", "hash", "card", "pin", "cvv"}

func sanitizeDetail(detail map[string]any) map[string]any {
	if len(detail) == 0 {
		return nil
	}
	out := make(map[string]any, len(detail))
	for k, v := range detail {
		lower := strings.ToLower(k)
		drop := false
		for _, bad := range sensitiveDetailKeys {
			if strings.Contains(lower, bad) {
				drop = true
				break
			}
		}
		if drop {
			continue
		}
		if nested, ok := v.(map[string]any); ok {
			v = sanitizeDetail(nested)
		}
		out[k] = v
	}
	return out
}

// record mencatat aksi penting. Pelaku dari context (util.WithActor) bila UserID kosong, IP dari
// context bila kosong. Kegagalan menulis log hanya dilaporkan di log aplikasi dan tidak menggagalkan
// request user.
func (u usecase) record(ctx context.Context, e entity.AuditEntry) {
	if e.UserID == "" {
		e.UserID = util.ActorFrom(ctx)
	}
	if e.UserID == "" {
		return // audit_logs.user_id wajib; aksi tanpa pelaku (sistem) tidak dicatat
	}
	if e.IPAddress == "" {
		e.IPAddress = util.ClientIPFrom(ctx)
	}
	e.Detail = sanitizeDetail(e.Detail)
	if err := u.audit.InsertAuditLog(ctx, e); err != nil {
		slog.ErrorContext(ctx, "failed to write audit log", "action", e.Action, "user_id", e.UserID, "error", err)
	}
}

var actionPattern = regexp.MustCompile(`^[A-Z][A-Z0-9_]{0,63}$`)

// ListAuditLogs: semua merchant, hanya superadmin.
func (u usecase) ListAuditLogs(ctx context.Context, actor util.AccessClaims, req entity.ListAuditLogsReq) (entity.AuditLogPage, error) {
	if err := requireSuperadmin(actor); err != nil {
		return entity.AuditLogPage{}, err
	}
	return u.listAuditLogs(ctx, req, false)
}

// ListTenantAuditLogs: hanya log milik merchant dari token, hanya owner. merchantId dari client diabaikan.
func (u usecase) ListTenantAuditLogs(ctx context.Context, actor util.AccessClaims, req entity.ListAuditLogsReq) (entity.AuditLogPage, error) {
	if actor.Role != roleOwner {
		return entity.AuditLogPage{}, util.ErrForbidden
	}
	ctx, err := u.withTenant(ctx, actor)
	if err != nil {
		return entity.AuditLogPage{}, err
	}
	req.MerchantID = util.TenantFrom(ctx) // dari token, bukan input client
	return u.listAuditLogs(ctx, req, true)
}

// merchantTrusted true berarti req.MerchantID berasal dari token, bukan dari client, jadi tidak divalidasi.
func (u usecase) listAuditLogs(ctx context.Context, req entity.ListAuditLogsReq, merchantTrusted bool) (entity.AuditLogPage, error) {
	var errs []util.FieldError
	add := func(field, msg string) { errs = append(errs, util.FieldError{Field: field, Message: msg}) }

	if req.Page == 0 {
		req.Page = 1
	}
	if req.PerPage == 0 {
		req.PerPage = defaultPerPage
	}
	if req.Page < 1 || req.Page > 1_000_000 {
		add("page", "must be >= 1")
	}
	if req.PerPage < 1 || req.PerPage > maxPerPage {
		add("perPage", "must be between 1 and 100")
	}
	if !merchantTrusted && req.MerchantID != "" && !IsValidUUID(req.MerchantID) {
		add("merchantId", "must be a valid ID")
	}
	if req.UserID != "" && !IsValidUUID(req.UserID) {
		add("userId", "must be a valid ID")
	}
	req.Action = strings.ToUpper(strings.TrimSpace(req.Action))
	if req.Action != "" && !actionPattern.MatchString(req.Action) {
		add("action", "must be an action name such as MERCHANT_UPDATED")
	}
	req.TargetType = strings.ToUpper(strings.TrimSpace(req.TargetType))
	if req.TargetType != "" && !actionPattern.MatchString(req.TargetType) {
		add("targetType", "must be a target type such as MERCHANT")
	}
	if len(req.TargetID) > 64 {
		add("targetId", "is too long")
	}
	var err error
	if req.FromTime, err = parseAuditTime(req.From, false); err != nil {
		add("from", "must be RFC3339 or YYYY-MM-DD")
	}
	if req.ToTime, err = parseAuditTime(req.To, true); err != nil {
		add("to", "must be RFC3339 or YYYY-MM-DD")
	}
	if req.FromTime != nil && req.ToTime != nil && !req.FromTime.Before(*req.ToTime) {
		add("to", "must be after from")
	}
	if len(errs) > 0 {
		return entity.AuditLogPage{}, &util.ValidationError{Errors: errs}
	}

	items, total, err := u.audit.ListAuditLogs(ctx, req)
	if err != nil {
		return entity.AuditLogPage{}, err
	}
	if items == nil {
		items = []entity.AuditLog{}
	}
	last := (total + req.PerPage - 1) / req.PerPage
	if last < 1 {
		last = 1
	}
	return entity.AuditLogPage{Items: items, Pagination: entity.Pagination{Page: req.Page, PerPage: req.PerPage, Total: total, LastPage: last}}, nil
}

// parseAuditTime menerima RFC3339 atau tanggal (YYYY-MM-DD). Tanggal untuk batas atas ("to") berarti
// akhir hari itu: dikembalikan sebagai awal hari berikutnya (batas eksklusif).
func parseAuditTime(v string, upperBound bool) (*time.Time, error) {
	v = strings.TrimSpace(v)
	if v == "" {
		return nil, nil
	}
	if t, err := time.Parse(time.RFC3339, v); err == nil {
		t = t.UTC()
		return &t, nil
	}
	t, err := time.Parse("2006-01-02", v)
	if err != nil {
		return nil, err
	}
	if upperBound {
		t = t.AddDate(0, 0, 1)
	}
	return &t, nil
}
