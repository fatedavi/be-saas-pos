package entity

import (
	"encoding/json"
	"time"
)

// AuditEntry adalah satu baris yang akan ditulis ke audit_logs.
type AuditEntry struct {
	UserID     string
	MerchantID string // kosong untuk aksi tingkat platform
	Action     string
	TargetType string
	TargetID   string
	IPAddress  string
	Detail     map[string]any
}

// AuditLog adalah baris audit_logs untuk API baca.
type AuditLog struct {
	AuditLogID string          `json:"auditLogId"`
	UserID     string          `json:"userId"`
	UserName   string          `json:"userName"`
	MerchantID *string         `json:"merchantId"`
	Action     string          `json:"action"`
	TargetType *string         `json:"targetType"`
	TargetID   *string         `json:"targetId"`
	Detail     json.RawMessage `json:"detail"`
	IPAddress  *string         `json:"ipAddress"`
	CreatedAt  time.Time       `json:"createdAt"`
}

// ListAuditLogsReq adalah filter API baca. From/To berupa teks mentah dari query (divalidasi usecase).
type ListAuditLogsReq struct {
	MerchantID string
	UserID     string
	Action     string
	TargetType string
	TargetID   string
	From       string
	To         string
	Page       int
	PerPage    int

	// Terisi usecase setelah validasi.
	FromTime *time.Time
	ToTime   *time.Time
}

type AuditLogPage struct {
	Items      []AuditLog `json:"items"`
	Pagination Pagination `json:"pagination"`
}
