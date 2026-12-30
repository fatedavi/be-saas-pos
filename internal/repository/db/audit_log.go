package db

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/fatedavi/be-saas-pos/internal/entity"
)

// auditRepository hanya menyediakan Insert dan List. audit_logs tidak punya tombol ubah atau hapus
// di aplikasi, dan tabelnya tidak punya kolom audit default.
type auditRepository struct {
	db *sql.DB
}

func NewAuditRepository(db *sql.DB) auditRepository { return auditRepository{db: db} }

func (r auditRepository) InsertAuditLog(ctx context.Context, e entity.AuditEntry) error {
	var detail any
	if len(e.Detail) > 0 {
		b, err := json.Marshal(e.Detail)
		if err != nil {
			return fmt.Errorf("marshal audit detail: %w", err)
		}
		detail = string(b)
	}
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO audit_logs (user_id, merchant_id, action, target_type, target_id, ip_address, detail)
		VALUES ($1, NULLIF($2, '')::uuid, $3, NULLIF($4, ''), NULLIF($5, ''), NULLIF($6, ''), $7::jsonb)`,
		e.UserID, e.MerchantID, e.Action, e.TargetType, e.TargetID, e.IPAddress, detail)
	return err
}

func (r auditRepository) ListAuditLogs(ctx context.Context, req entity.ListAuditLogsReq) ([]entity.AuditLog, int, error) {
	var where []string
	var args []any
	arg := func(v any) string {
		args = append(args, v)
		return fmt.Sprintf("$%d", len(args))
	}
	if req.MerchantID != "" {
		where = append(where, "a.merchant_id = "+arg(req.MerchantID)+"::uuid")
	}
	if req.UserID != "" {
		where = append(where, "a.user_id = "+arg(req.UserID)+"::uuid")
	}
	if req.Action != "" {
		where = append(where, "a.action = "+arg(req.Action))
	}
	if req.TargetType != "" {
		where = append(where, "a.target_type = "+arg(req.TargetType))
	}
	if req.TargetID != "" {
		where = append(where, "a.target_id = "+arg(req.TargetID))
	}
	if req.FromTime != nil {
		where = append(where, "a.created_at >= "+arg(*req.FromTime))
	}
	if req.ToTime != nil {
		where = append(where, "a.created_at < "+arg(*req.ToTime))
	}
	clause := ""
	if len(where) > 0 {
		clause = " WHERE " + strings.Join(where, " AND ")
	}

	var total int
	if err := r.db.QueryRowContext(ctx, `SELECT count(*) FROM audit_logs a`+clause, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	// #nosec G202 -- clause hanya berisi fragmen tetap dengan placeholder; nilai filter lewat argumen
	query := `
		SELECT a.audit_log_id, a.user_id, u.name, a.merchant_id::text, a.action, a.target_type, a.target_id,
		       a.detail, a.ip_address, a.created_at
		FROM audit_logs a JOIN users u ON u.user_id = a.user_id` + clause + `
		ORDER BY a.created_at DESC, a.audit_log_id
		LIMIT ` + arg(req.PerPage) + ` OFFSET ` + arg((req.Page-1)*req.PerPage)
	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, 0, err
	}
	defer func() { _ = rows.Close() }()

	items := []entity.AuditLog{}
	for rows.Next() {
		var l entity.AuditLog
		var merchant, targetType, targetID, ip sql.NullString
		var detail []byte
		if err := rows.Scan(&l.AuditLogID, &l.UserID, &l.UserName, &merchant, &l.Action, &targetType, &targetID, &detail, &ip, &l.CreatedAt); err != nil {
			return nil, 0, err
		}
		l.MerchantID, l.TargetType, l.TargetID, l.IPAddress = nullable(merchant), nullable(targetType), nullable(targetID), nullable(ip)
		if len(detail) > 0 {
			l.Detail = json.RawMessage(detail)
		}
		items = append(items, l)
	}
	return items, total, rows.Err()
}

func nullable(s sql.NullString) *string {
	if !s.Valid {
		return nil
	}
	return &s.String
}
