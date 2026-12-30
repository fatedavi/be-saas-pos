package usecase

import (
	"context"
	"time"

	"github.com/fatedavi/be-saas-pos/internal/entity"
)

// Interfaces for every repository / adapter the usecase layer depends on.
// Implementations live in internal/repository/...; mocks are generated
// into internal/_mock/ with `make generate-mock`.

// authRepository menyimpan user, merchant, menu, dan sesi untuk alur login.
type authRepository interface {
	// GetUserByEmail mengambil staff aktif (bukan customer) berdasarkan email,
	// tanpa membedakan huruf besar/kecil. Mengembalikan util.ErrResourceNotFound bila tidak ada.
	GetUserByEmail(ctx context.Context, email string) (entity.User, error)
	// GetUserByID sama seperti GetUserByEmail tetapi berdasarkan ID.
	GetUserByID(ctx context.Context, userID string) (entity.User, error)
	GetMerchantByID(ctx context.Context, merchantID string) (entity.Merchant, error)
	// ListMenus mengembalikan role_menus yang dipotong plan_menus.
	// planID nil (user platform) berarti hanya role_menus yang dipakai.
	ListMenus(ctx context.Context, roleID int, planID *int) ([]entity.Menu, error)

	// RegisterFailedLogin menambah hitungan gagal secara atomik dan mengunci akun
	// sampai lockedUntil bila hitungan mencapai maxAttempts.
	// Mengembalikan true bila akun terkunci oleh percobaan ini.
	RegisterFailedLogin(ctx context.Context, userID string, maxAttempts int, lockedUntil time.Time) (bool, error)
	// ResetLoginFailures mengosongkan hitungan gagal dan kunci akun.
	ResetLoginFailures(ctx context.Context, userID string) error

	CreateSession(ctx context.Context, s entity.Session) error
	// GetSessionByHash mengembalikan util.ErrResourceNotFound bila hash tidak dikenal.
	GetSessionByHash(ctx context.Context, hash string) (entity.Session, error)
	// RotateSession mencabut sesi lama dan membuat sesi baru dalam satu transaksi.
	// Mengembalikan false (tanpa membuat sesi baru) bila sesi lama sudah dicabut lebih dulu.
	RotateSession(ctx context.Context, oldSessionID string, next entity.Session) (bool, error)
	RevokeSession(ctx context.Context, sessionID string) error
	RevokeAllUserSessions(ctx context.Context, userID string) error

	// UpdatePassword mengganti hash, menghapus tanda wajib ganti password dan hitungan gagal,
	// dan mencabut semua sesi user dalam satu transaksi.
	UpdatePassword(ctx context.Context, userID, passwordHash string) error
}

// ruleRepository membaca aturan validasi dari system_configs (baris aktif saja).
type ruleRepository interface {
	GetRuleValues(ctx context.Context, keys []string) (map[string]string, error)
}

// statusRepository membaca master data status merchant (baris aktif, urut sort_order).
type statusRepository interface {
	ListMerchantStatuses(ctx context.Context) ([]entity.MerchantStatus, error)
}

// configRepository menggabungkan data referensi: aturan dan master status.
type configRepository interface {
	ruleRepository
	statusRepository
}

// merchantRepository menyimpan merchant beserta akun owner-nya (khusus superadmin).
type merchantRepository interface {
	// PlanExists true bila plan ada dan aktif.
	PlanExists(ctx context.Context, planID int) (bool, error)
	// CreateMerchantWithOwner membuat merchant dan akun owner dalam satu transaksi.
	// Mengembalikan util.ErrSlugExists atau util.ErrEmailExists bila bentrok, dan
	// *util.ValidationError bila plan/template/merchant pusat tidak ada.
	CreateMerchantWithOwner(ctx context.Context, m entity.NewMerchant) (entity.PlatformMerchant, entity.OwnerInfo, error)
	// GetPlatformMerchant mengembalikan util.ErrResourceNotFound bila tidak ada.
	GetPlatformMerchant(ctx context.Context, merchantID string) (entity.PlatformMerchant, error)
	ListPlatformMerchants(ctx context.Context, req entity.ListMerchantsReq) ([]entity.PlatformMerchant, int, error)
	// UpdateMerchant menulis kolom yang boleh diubah. Bila IsActive false, semua sesi
	// user merchant itu dicabut dalam transaksi yang sama.
	// GetTenantMerchant membaca merchant milik tenant di context (util.WithTenant).
	GetTenantMerchant(ctx context.Context) (entity.TenantMerchant, error)
	UpdateMerchant(ctx context.Context, m entity.PlatformMerchant) (entity.PlatformMerchant, error)
}

// superadminRepository dipakai untuk membuat superadmin pertama saat app start.
type superadminRepository interface {
	// CreateSuperadminIfNone membuat superadmin hanya bila belum ada satu pun.
	// Mengembalikan true bila baris dibuat.
	CreateSuperadminIfNone(ctx context.Context, s entity.NewSuperadmin) (bool, error)
}

// auditRepository hanya punya Insert dan List: audit_logs tidak bisa diubah atau dihapus lewat aplikasi.
type auditRepository interface {
	InsertAuditLog(ctx context.Context, e entity.AuditEntry) error
	ListAuditLogs(ctx context.Context, req entity.ListAuditLogsReq) ([]entity.AuditLog, int, error)
}
