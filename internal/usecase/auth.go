package usecase

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"

	"github.com/fatedavi/be-saas-pos/internal/entity"
	"github.com/fatedavi/be-saas-pos/util"
)

const (
	maxEmailLength          = 255
	merchantStatusSuspended = "SUSPENDED"
)

// Login memverifikasi email dan password, lalu membuka sesi baru.
// Setelah auth.max_failed_attempts kali gagal, akun dikunci selama auth.lock_duration_minutes
// (keduanya dari system_configs).
func (u usecase) Login(ctx context.Context, req entity.LoginReq) (entity.AuthSession, error) {
	email := strings.ToLower(strings.TrimSpace(req.Email))
	if err := validateLogin(email, req.Password); err != nil {
		return entity.AuthSession{}, err
	}

	user, err := u.auth.GetUserByEmail(ctx, email)
	if errors.Is(err, util.ErrResourceNotFound) {
		_, _ = util.VerifyPassword(req.Password, u.dummyHash) // samakan waktu respons
		return entity.AuthSession{}, util.ErrInvalidCredentials
	}
	if err != nil {
		return entity.AuthSession{}, fmt.Errorf("get user by email: %w", err)
	}

	loginRule := u.rules.Login(ctx)
	now := u.now()
	if user.LockedUntil != nil {
		if now.Before(*user.LockedUntil) {
			return entity.AuthSession{}, &util.LockedError{RetryAfter: user.LockedUntil.Sub(now)}
		}
		// Masa kunci sudah lewat: mulai hitungan dari nol.
		if err := u.auth.ResetLoginFailures(ctx, user.UserID); err != nil {
			return entity.AuthSession{}, fmt.Errorf("reset login failures: %w", err)
		}
		user.FailedLoginAttempts, user.LockedUntil = 0, nil
	}

	ok, err := util.VerifyPassword(req.Password, user.PasswordHash)
	if err != nil {
		// Hash di database rusak: bukan salah user, jangan dihitung sebagai percobaan gagal.
		return entity.AuthSession{}, fmt.Errorf("verify password for user %s: %w", user.UserID, err)
	}
	if !ok {
		locked, err := u.auth.RegisterFailedLogin(ctx, user.UserID, loginRule.MaxFailedAttempts, now.Add(loginRule.LockDuration))
		if err != nil {
			return entity.AuthSession{}, fmt.Errorf("register failed login: %w", err)
		}
		if locked {
			slog.WarnContext(ctx, "account locked after failed logins", "user_id", user.UserID)
			u.record(ctx, entity.AuditEntry{UserID: user.UserID, MerchantID: user.MerchantID, Action: auditAccountLocked,
				TargetType: targetUser, TargetID: user.UserID, IPAddress: req.IPAddress})
			return entity.AuthSession{}, &util.LockedError{RetryAfter: loginRule.LockDuration}
		}
		u.record(ctx, entity.AuditEntry{UserID: user.UserID, MerchantID: user.MerchantID, Action: auditLoginFailed,
			TargetType: targetUser, TargetID: user.UserID, IPAddress: req.IPAddress})
		return entity.AuthSession{}, util.ErrInvalidCredentials
	}

	merchant, err := u.activeMerchant(ctx, user)
	if err != nil {
		return entity.AuthSession{}, err
	}

	if user.FailedLoginAttempts > 0 || user.LockedUntil != nil {
		if err := u.auth.ResetLoginFailures(ctx, user.UserID); err != nil {
			return entity.AuthSession{}, fmt.Errorf("reset login failures: %w", err)
		}
	}

	session, err := u.buildSession(ctx, user, merchant)
	if err != nil {
		return entity.AuthSession{}, err
	}
	if err := u.storeNewRefreshToken(ctx, &session, user.UserID, req.UserAgent, req.IPAddress, ""); err != nil {
		return entity.AuthSession{}, err
	}
	u.record(ctx, entity.AuditEntry{UserID: user.UserID, MerchantID: user.MerchantID, Action: auditLogin,
		TargetType: targetUser, TargetID: user.UserID, IPAddress: req.IPAddress})
	return session, nil
}

// Refresh menukar refresh token dengan access token baru dan refresh token baru.
// Refresh token yang sudah dipakai (dicabut) lalu dipakai lagi dianggap dicuri:
// semua sesi user itu dicabut.
func (u usecase) Refresh(ctx context.Context, refreshToken string, meta entity.ClientMeta) (entity.AuthSession, error) {
	if refreshToken == "" {
		return entity.AuthSession{}, util.ErrRefreshInvalid
	}
	current, err := u.auth.GetSessionByHash(ctx, util.HashToken(refreshToken))
	if errors.Is(err, util.ErrResourceNotFound) {
		return entity.AuthSession{}, util.ErrRefreshInvalid
	}
	if err != nil {
		return entity.AuthSession{}, fmt.Errorf("get session: %w", err)
	}

	if current.RevokedAt != nil {
		slog.WarnContext(ctx, "revoked refresh token reused, revoking all sessions", "user_id", current.UserID)
		if err := u.auth.RevokeAllUserSessions(ctx, current.UserID); err != nil {
			return entity.AuthSession{}, fmt.Errorf("revoke all sessions: %w", err)
		}
		u.recordForUser(ctx, current.UserID, auditRefreshReuse, meta.IPAddress)
		return entity.AuthSession{}, util.ErrRefreshInvalid
	}
	if !u.now().Before(current.ExpiresAt) {
		return entity.AuthSession{}, util.ErrRefreshInvalid
	}

	user, err := u.auth.GetUserByID(ctx, current.UserID)
	if errors.Is(err, util.ErrResourceNotFound) {
		return entity.AuthSession{}, util.ErrRefreshInvalid // user dinonaktifkan atau dihapus
	}
	if err != nil {
		return entity.AuthSession{}, fmt.Errorf("get user: %w", err)
	}
	merchant, err := u.activeMerchant(ctx, user)
	if err != nil {
		return entity.AuthSession{}, err
	}

	session, err := u.buildSession(ctx, user, merchant)
	if err != nil {
		return entity.AuthSession{}, err
	}
	if err := u.storeNewRefreshToken(ctx, &session, user.UserID, meta.UserAgent, meta.IPAddress, current.SessionID); err != nil {
		return entity.AuthSession{}, err
	}
	return session, nil
}

// Logout mencabut sesi milik user yang sedang login. Token tidak dikenal atau
// sudah dicabut dianggap sukses (logout bersifat idempoten).
func (u usecase) Logout(ctx context.Context, userID, refreshToken string) error {
	if refreshToken == "" {
		return nil
	}
	current, err := u.auth.GetSessionByHash(ctx, util.HashToken(refreshToken))
	if errors.Is(err, util.ErrResourceNotFound) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("get session: %w", err)
	}
	// Jangan izinkan user mencabut sesi milik orang lain.
	if current.UserID != userID || current.RevokedAt != nil {
		return nil
	}
	if err := u.auth.RevokeSession(ctx, current.SessionID); err != nil {
		return fmt.Errorf("revoke session: %w", err)
	}
	u.recordForUser(ctx, userID, auditLogout, "")
	return nil
}

// recordForUser mencatat aksi auth untuk user tertentu; merchant-nya dicari dari data user.
func (u usecase) recordForUser(ctx context.Context, userID, action, ip string) {
	merchantID := ""
	if user, err := u.auth.GetUserByID(ctx, userID); err == nil {
		merchantID = user.MerchantID
	}
	u.record(ctx, entity.AuditEntry{UserID: userID, MerchantID: merchantID, Action: action,
		TargetType: targetUser, TargetID: userID, IPAddress: ip})
}

// ChangePassword mengganti password user yang sedang login. Password lama wajib benar
// (salah dihitung sebagai percobaan gagal, sama seperti login). Semua sesi lama dicabut,
// lalu sesi baru dibuka sehingga user tetap login di perangkat ini.
func (u usecase) ChangePassword(ctx context.Context, actor util.AccessClaims, req entity.ChangePasswordReq, meta entity.ClientMeta) (entity.AuthSession, error) {
	policy := u.rules.Password(ctx)
	var errs []util.FieldError
	add := func(field, msg string) { errs = append(errs, util.FieldError{Field: field, Message: msg}) }
	switch {
	case req.CurrentPassword == "":
		add("currentPassword", "must not be empty")
	case len(req.CurrentPassword) > util.MaxPasswordLength:
		add("currentPassword", "is too long")
	}
	switch {
	case len(req.NewPassword) < policy.MinLength || len(req.NewPassword) > policy.MaxLength:
		add("newPassword", fmt.Sprintf("must be %d-%d characters", policy.MinLength, policy.MaxLength))
	case req.NewPassword == req.CurrentPassword:
		add("newPassword", "must be different from the current password")
	}
	if req.NewPasswordConfirmation != req.NewPassword {
		add("newPasswordConfirmation", "does not match newPassword")
	}
	if len(errs) > 0 {
		return entity.AuthSession{}, &util.ValidationError{Errors: errs}
	}

	user, err := u.auth.GetUserByID(ctx, actor.UserID)
	if errors.Is(err, util.ErrResourceNotFound) {
		return entity.AuthSession{}, util.ErrUnauthenticated // user dinonaktifkan sejak token terbit
	}
	if err != nil {
		return entity.AuthSession{}, fmt.Errorf("get user: %w", err)
	}

	loginRule := u.rules.Login(ctx)
	now := u.now()
	if user.LockedUntil != nil {
		if now.Before(*user.LockedUntil) {
			return entity.AuthSession{}, &util.LockedError{RetryAfter: user.LockedUntil.Sub(now)}
		}
		if err := u.auth.ResetLoginFailures(ctx, user.UserID); err != nil {
			return entity.AuthSession{}, fmt.Errorf("reset login failures: %w", err)
		}
	}
	ok, err := util.VerifyPassword(req.CurrentPassword, user.PasswordHash)
	if err != nil {
		return entity.AuthSession{}, fmt.Errorf("verify password for user %s: %w", user.UserID, err)
	}
	if !ok {
		locked, err := u.auth.RegisterFailedLogin(ctx, user.UserID, loginRule.MaxFailedAttempts, now.Add(loginRule.LockDuration))
		if err != nil {
			return entity.AuthSession{}, fmt.Errorf("register failed login: %w", err)
		}
		if locked {
			u.record(ctx, entity.AuditEntry{UserID: user.UserID, MerchantID: user.MerchantID, Action: auditAccountLocked,
				TargetType: targetUser, TargetID: user.UserID, IPAddress: meta.IPAddress})
			return entity.AuthSession{}, &util.LockedError{RetryAfter: loginRule.LockDuration}
		}
		return entity.AuthSession{}, &util.ValidationError{Errors: []util.FieldError{{Field: "currentPassword", Message: "is incorrect"}}}
	}

	merchant, err := u.activeMerchant(ctx, user)
	if err != nil {
		return entity.AuthSession{}, err
	}
	hash, err := util.HashPassword(req.NewPassword)
	if err != nil {
		return entity.AuthSession{}, fmt.Errorf("hash password: %w", err)
	}
	if err := u.auth.UpdatePassword(ctx, user.UserID, hash); err != nil {
		return entity.AuthSession{}, fmt.Errorf("update password: %w", err)
	}

	user.MustChangePassword = false
	session, err := u.buildSession(ctx, user, merchant)
	if err != nil {
		return entity.AuthSession{}, err
	}
	if err := u.storeNewRefreshToken(ctx, &session, user.UserID, meta.UserAgent, meta.IPAddress, ""); err != nil {
		return entity.AuthSession{}, err
	}
	u.record(ctx, entity.AuditEntry{UserID: user.UserID, MerchantID: user.MerchantID, Action: auditPasswordChanged,
		TargetType: targetUser, TargetID: user.UserID, IPAddress: meta.IPAddress})
	return session, nil
}

// ParseAccessToken memverifikasi access token (tanpa akses database).
func (u usecase) ParseAccessToken(token string) (util.AccessClaims, error) {
	return u.tokens.Parse(token)
}

func (u usecase) activeMerchant(ctx context.Context, user entity.User) (*entity.Merchant, error) {
	if user.MerchantID == "" {
		return nil, nil // user platform
	}
	m, err := u.auth.GetMerchantByID(ctx, user.MerchantID)
	if errors.Is(err, util.ErrResourceNotFound) {
		return nil, util.ErrMerchantSuspended
	}
	if err != nil {
		return nil, fmt.Errorf("get merchant: %w", err)
	}
	// Perilaku status dibaca dari master data. Status tak dikenal dianggap tidak boleh login.
	statuses, err := u.statuses.get(ctx)
	if err != nil {
		return nil, fmt.Errorf("load merchant statuses: %w", err)
	}
	if st, known := statuses.byCode[m.Status]; !m.IsActive || !known || !st.AllowLogin {
		return nil, util.ErrMerchantSuspended
	}
	return &m, nil
}

// buildSession menyusun response sesi tanpa refresh token.
func (u usecase) buildSession(ctx context.Context, user entity.User, merchant *entity.Merchant) (entity.AuthSession, error) {
	var planID *int
	merchantID := ""
	if merchant != nil {
		planID = &merchant.PlanID
		merchantID = merchant.MerchantID
	}
	menus, err := u.auth.ListMenus(ctx, user.RoleID, planID)
	if err != nil {
		return entity.AuthSession{}, fmt.Errorf("list menus: %w", err)
	}
	if menus == nil {
		menus = []entity.Menu{}
	}
	access, err := u.tokens.Issue(user.UserID, merchantID, user.RoleName, user.MustChangePassword)
	if err != nil {
		return entity.AuthSession{}, fmt.Errorf("issue access token: %w", err)
	}

	session := entity.AuthSession{
		AccessToken: access,
		TokenType:   "Bearer",
		ExpiresIn:   int(u.tokens.TTL().Seconds()),
		User: entity.UserInfo{
			UserID: user.UserID, Name: user.Name, Email: user.Email, Phone: user.Phone,
			Role: entity.RoleInfo{RoleID: user.RoleID, Name: user.RoleName},
		},
		Menus:              menus,
		Outlets:            []entity.OutletInfo{},
		MustChangePassword: user.MustChangePassword,
	}
	if merchant != nil {
		session.Merchant = &entity.MerchantInfo{
			MerchantID: merchant.MerchantID, Name: merchant.Name, Slug: merchant.Slug,
			Status: merchant.Status, PlanID: merchant.PlanID, IsBranch: merchant.IsBranch,
		}
		// Daftar outlet lain menunggu keputusan akses cabang; sementara hanya outlet saat ini.
		session.Outlets = []entity.OutletInfo{{MerchantID: merchant.MerchantID, Name: merchant.Name, IsCurrent: true}}
	}
	return session, nil
}

// storeNewRefreshToken membuat refresh token baru, menyimpan hash-nya, dan mengisinya ke session.
// Bila oldSessionID tidak kosong, sesi lama dicabut dalam transaksi yang sama (rotasi).
func (u usecase) storeNewRefreshToken(ctx context.Context, session *entity.AuthSession, userID, userAgent, ip, oldSessionID string) error {
	token, err := util.RandomToken(32)
	if err != nil {
		return err
	}
	expires := u.now().Add(u.config.Auth.RefreshTokenTTL)
	next := entity.Session{
		UserID:           userID,
		RefreshTokenHash: util.HashToken(token),
		ExpiresAt:        expires,
		UserAgent:        truncate(userAgent, 512),
		IPAddress:        truncate(ip, 45),
	}

	if oldSessionID == "" {
		if err := u.auth.CreateSession(ctx, next); err != nil {
			return fmt.Errorf("create session: %w", err)
		}
	} else {
		rotated, err := u.auth.RotateSession(ctx, oldSessionID, next)
		if err != nil {
			return fmt.Errorf("rotate session: %w", err)
		}
		if !rotated {
			// Dua request memakai token yang sama bersamaan: perlakukan sebagai pemakaian ulang.
			slog.WarnContext(ctx, "refresh token already rotated, revoking all sessions", "user_id", userID)
			if err := u.auth.RevokeAllUserSessions(ctx, userID); err != nil {
				return fmt.Errorf("revoke all sessions: %w", err)
			}
			return util.ErrRefreshInvalid
		}
	}
	session.RefreshToken = token
	session.RefreshExpiresAt = expires
	return nil
}

func validateLogin(email, password string) error {
	var errs []util.FieldError
	at := strings.IndexByte(email, '@')
	switch {
	case email == "":
		errs = append(errs, util.FieldError{Field: "email", Message: "must not be empty"})
	case len(email) > maxEmailLength || at <= 0 || at == len(email)-1 || strings.Count(email, "@") != 1:
		errs = append(errs, util.FieldError{Field: "email", Message: "must be a valid email address"})
	}
	switch {
	case password == "":
		errs = append(errs, util.FieldError{Field: "password", Message: "must not be empty"})
	case len(password) > util.MaxPasswordLength:
		errs = append(errs, util.FieldError{Field: "password", Message: "is too long"})
	}
	if len(errs) > 0 {
		return &util.ValidationError{Errors: errs}
	}
	return nil
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return strings.ToValidUTF8(s[:n], "") // jangan menyisakan separuh karakter UTF-8
}
