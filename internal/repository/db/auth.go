package db

import (
	"context"
	"database/sql"
	"time"

	"github.com/fatedavi/be-saas-pos/internal/entity"
	"github.com/fatedavi/be-saas-pos/util"
)

type authRepository struct {
	db *sql.DB
}

func NewAuthRepository(db *sql.DB) authRepository {
	return authRepository{db: db}
}

const userSelect = `
	SELECT u.user_id, u.name, u.email, COALESCE(u.phone, ''), u.password_hash,
	       u.role_id, r.name, COALESCE(u.merchant_id::text, ''),
	       u.must_change_password = 'Y', u.failed_login_attempts, u.locked_until
	FROM users u
	JOIN roles r ON r.role_id = u.role_id AND r.is_active = 'Y'
	WHERE u.is_customer = 'N' AND u.is_active = 'Y' AND `

func (r authRepository) scanUser(row *sql.Row) (entity.User, error) {
	var u entity.User
	var locked sql.NullTime
	err := row.Scan(&u.UserID, &u.Name, &u.Email, &u.Phone, &u.PasswordHash,
		&u.RoleID, &u.RoleName, &u.MerchantID,
		&u.MustChangePassword, &u.FailedLoginAttempts, &locked)
	if err != nil {
		return entity.User{}, util.HandleError(err)
	}
	if locked.Valid {
		t := locked.Time
		u.LockedUntil = &t
	}
	return u, nil
}

func (r authRepository) GetUserByEmail(ctx context.Context, email string) (entity.User, error) {
	return r.scanUser(r.db.QueryRowContext(ctx, userSelect+`lower(u.email) = lower($1)`, email))
}

func (r authRepository) GetUserByID(ctx context.Context, userID string) (entity.User, error) {
	return r.scanUser(r.db.QueryRowContext(ctx, userSelect+`u.user_id = $1`, userID))
}

func (r authRepository) GetMerchantByID(ctx context.Context, merchantID string) (entity.Merchant, error) {
	var m entity.Merchant
	var isBranch, isActive string
	err := r.db.QueryRowContext(ctx, `
		SELECT merchant_id, name, slug, status, plan_id, is_branch, is_active
		FROM merchants WHERE merchant_id = $1`, merchantID).
		Scan(&m.MerchantID, &m.Name, &m.Slug, &m.Status, &m.PlanID, &isBranch, &isActive)
	if err != nil {
		return entity.Merchant{}, util.HandleError(err)
	}
	m.IsBranch = isBranch == "Y"
	m.IsActive = isActive == "Y"
	return m, nil
}

func (r authRepository) ListMenus(ctx context.Context, roleID int, planID *int) ([]entity.Menu, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT m.menu_id, m.name, COALESCE(m.description, ''), m.path, m.icon, m.sort_order, m.parent_id::text
		FROM menus m
		JOIN role_menus rm ON rm.menu_id = m.menu_id AND rm.role_id = $1 AND rm.is_active = 'Y'
		WHERE m.is_active = 'Y'
		  AND ($2::int IS NULL OR EXISTS (
		        SELECT 1 FROM plan_menus pm
		        WHERE pm.menu_id = m.menu_id AND pm.plan_id = $2 AND pm.is_active = 'Y'))
		-- urutan pohon: induk menurut sort_order, tiap induk diikuti anak-anaknya
		ORDER BY COALESCE((SELECT p.sort_order FROM menus p WHERE p.menu_id = m.parent_id), m.sort_order),
		         (m.parent_id IS NOT NULL), m.sort_order, m.name`, roleID, planID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	menus := []entity.Menu{}
	for rows.Next() {
		var m entity.Menu
		if err := rows.Scan(&m.MenuID, &m.Name, &m.Description, &m.Path, &m.Icon, &m.SortOrder, &m.ParentID); err != nil {
			return nil, err
		}
		menus = append(menus, m)
	}
	return menus, rows.Err()
}

func (r authRepository) RegisterFailedLogin(ctx context.Context, userID string, maxAttempts int, lockedUntil time.Time) (bool, error) {
	// Di UPDATE, nilai kolom di sisi kanan adalah nilai lama, sehingga
	// failed_login_attempts + 1 adalah hitungan baru. Satu statement = atomik
	// walau ada beberapa percobaan bersamaan.
	var locked bool
	err := r.db.QueryRowContext(ctx, `
		UPDATE users SET -- audit:system (penghitung keamanan, bukan perubahan oleh user)
			failed_login_attempts = failed_login_attempts + 1,
			locked_until = CASE WHEN failed_login_attempts + 1 >= $2 THEN $3 ELSE locked_until END,
			updated_at = now()
		WHERE user_id = $1
		RETURNING failed_login_attempts >= $2`, userID, maxAttempts, lockedUntil).Scan(&locked)
	if err != nil {
		return false, util.HandleError(err)
	}
	return locked, nil
}

func (r authRepository) ResetLoginFailures(ctx context.Context, userID string) error {
	_, err := r.db.ExecContext(ctx, `
		UPDATE users SET failed_login_attempts = 0, locked_until = NULL, updated_at = now() -- audit:system
		WHERE user_id = $1`, userID)
	return err
}

const insertSession = `
	INSERT INTO sessions (user_id, refresh_token_hash, expires_at, user_agent, ip_address)
	VALUES ($1, $2, $3, NULLIF($4, ''), NULLIF($5, ''))`

func (r authRepository) CreateSession(ctx context.Context, s entity.Session) error {
	_, err := r.db.ExecContext(ctx, insertSession, s.UserID, s.RefreshTokenHash, s.ExpiresAt, s.UserAgent, s.IPAddress)
	return err
}

func (r authRepository) GetSessionByHash(ctx context.Context, hash string) (entity.Session, error) {
	var s entity.Session
	var revoked sql.NullTime
	err := r.db.QueryRowContext(ctx, `
		SELECT session_id, user_id, refresh_token_hash, expires_at, revoked_at
		FROM sessions WHERE refresh_token_hash = $1`, hash).
		Scan(&s.SessionID, &s.UserID, &s.RefreshTokenHash, &s.ExpiresAt, &revoked)
	if err != nil {
		return entity.Session{}, util.HandleError(err)
	}
	if revoked.Valid {
		t := revoked.Time
		s.RevokedAt = &t
	}
	return s, nil
}

func (r authRepository) RotateSession(ctx context.Context, oldSessionID string, next entity.Session) (bool, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }()

	// "revoked_at IS NULL" membuat hanya satu dari dua request bersamaan yang menang.
	res, err := tx.ExecContext(ctx, `
		UPDATE sessions SET revoked_at = now()
		WHERE session_id = $1 AND revoked_at IS NULL`, oldSessionID)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	if n == 0 {
		return false, nil
	}
	if _, err := tx.ExecContext(ctx, insertSession, next.UserID, next.RefreshTokenHash, next.ExpiresAt, next.UserAgent, next.IPAddress); err != nil {
		return false, err
	}
	if err := tx.Commit(); err != nil {
		return false, err
	}
	return true, nil
}

func (r authRepository) RevokeSession(ctx context.Context, sessionID string) error {
	_, err := r.db.ExecContext(ctx, `
		UPDATE sessions SET revoked_at = now() WHERE session_id = $1 AND revoked_at IS NULL`, sessionID)
	return err
}

func (r authRepository) RevokeAllUserSessions(ctx context.Context, userID string) error {
	_, err := r.db.ExecContext(ctx, `
		UPDATE sessions SET revoked_at = now() WHERE user_id = $1 AND revoked_at IS NULL`, userID)
	return err
}

func (r authRepository) UpdatePassword(ctx context.Context, userID, passwordHash string) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	// #nosec G202 -- hanya menyambung konstanta helper audit (audit.go), tanpa input user
	res, err := tx.ExecContext(ctx, `
		UPDATE users SET password_hash = $2, must_change_password = 'N',
			failed_login_attempts = 0, locked_until = NULL,
			`+auditSet("$3")+`
		WHERE user_id = $1`, userID, passwordHash, actorArg(ctx))
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return util.ErrResourceNotFound
	}
	// Semua refresh token lama dicabut; usecase membuka sesi baru untuk perangkat ini.
	if _, err := tx.ExecContext(ctx, `
		UPDATE sessions SET revoked_at = now() WHERE user_id = $1 AND revoked_at IS NULL`, userID); err != nil {
		return err
	}
	return tx.Commit()
}
