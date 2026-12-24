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
}
