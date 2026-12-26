package usecase

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/fatedavi/be-saas-pos/init/config"
	"github.com/fatedavi/be-saas-pos/internal/entity"
	"github.com/fatedavi/be-saas-pos/util"
)

// fakeAuthRepo meniru perilaku repository database (termasuk semantik SQL-nya).
type fakeAuthRepo struct {
	users     map[string]*entity.User // key: email
	merchants map[string]entity.Merchant
	menus     []entity.Menu
	menuPlan  *int // plan yang diterima ListMenus terakhir
	sessions  []*entity.Session
	nextID    int
	rotateErr bool // paksa RotateSession gagal karena sudah dicabut
}

func (f *fakeAuthRepo) byID(id string) *entity.User {
	for _, u := range f.users {
		if u.UserID == id {
			return u
		}
	}
	return nil
}
func (f *fakeAuthRepo) GetUserByEmail(_ context.Context, email string) (entity.User, error) {
	if u, ok := f.users[email]; ok {
		return *u, nil
	}
	return entity.User{}, util.ErrResourceNotFound
}
func (f *fakeAuthRepo) GetUserByID(_ context.Context, id string) (entity.User, error) {
	if u := f.byID(id); u != nil {
		return *u, nil
	}
	return entity.User{}, util.ErrResourceNotFound
}
func (f *fakeAuthRepo) GetMerchantByID(_ context.Context, id string) (entity.Merchant, error) {
	if m, ok := f.merchants[id]; ok {
		return m, nil
	}
	return entity.Merchant{}, util.ErrResourceNotFound
}
func (f *fakeAuthRepo) ListMenus(_ context.Context, _ int, planID *int) ([]entity.Menu, error) {
	f.menuPlan = planID
	return f.menus, nil
}
func (f *fakeAuthRepo) RegisterFailedLogin(_ context.Context, id string, max int, until time.Time) (bool, error) {
	u := f.byID(id)
	u.FailedLoginAttempts++
	if u.FailedLoginAttempts >= max {
		u.LockedUntil = &until
	}
	return u.FailedLoginAttempts >= max, nil
}
func (f *fakeAuthRepo) ResetLoginFailures(_ context.Context, id string) error {
	u := f.byID(id)
	u.FailedLoginAttempts, u.LockedUntil = 0, nil
	return nil
}
func (f *fakeAuthRepo) add(s entity.Session) *entity.Session {
	f.nextID++
	s.SessionID = string(rune('a' + f.nextID))
	f.sessions = append(f.sessions, &s)
	return f.sessions[len(f.sessions)-1]
}
func (f *fakeAuthRepo) CreateSession(_ context.Context, s entity.Session) error {
	f.add(s)
	return nil
}
func (f *fakeAuthRepo) GetSessionByHash(_ context.Context, h string) (entity.Session, error) {
	for _, s := range f.sessions {
		if s.RefreshTokenHash == h {
			return *s, nil
		}
	}
	return entity.Session{}, util.ErrResourceNotFound
}
func (f *fakeAuthRepo) RotateSession(_ context.Context, old string, next entity.Session) (bool, error) {
	if f.rotateErr {
		return false, nil
	}
	for _, s := range f.sessions {
		if s.SessionID == old {
			if s.RevokedAt != nil {
				return false, nil
			}
			now := time.Now()
			s.RevokedAt = &now
		}
	}
	f.add(next)
	return true, nil
}
func (f *fakeAuthRepo) RevokeSession(_ context.Context, id string) error {
	for _, s := range f.sessions {
		if s.SessionID == id && s.RevokedAt == nil {
			now := time.Now()
			s.RevokedAt = &now
		}
	}
	return nil
}
func (f *fakeAuthRepo) RevokeAllUserSessions(_ context.Context, userID string) error {
	for _, s := range f.sessions {
		if s.UserID == userID && s.RevokedAt == nil {
			now := time.Now()
			s.RevokedAt = &now
		}
	}
	return nil
}

const (
	testEmail    = "ahmad@kopi.id"
	testPassword = "Correct-Horse-9"
)

var baseTime = time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)

func newTestUsecase(t *testing.T, merchantStatus string) (usecase, *fakeAuthRepo, *time.Time) {
	t.Helper()
	hash, err := util.HashPassword(testPassword)
	if err != nil {
		t.Fatal(err)
	}
	repo := &fakeAuthRepo{
		users: map[string]*entity.User{
			testEmail:        {UserID: "u1", Name: "Ahmad", Email: testEmail, PasswordHash: hash, RoleID: 2, RoleName: "owner", MerchantID: "m1"},
			"root@kasora.id": {UserID: "u2", Name: "Root", Email: "root@kasora.id", PasswordHash: hash, RoleID: 1, RoleName: "superadmin"},
		},
		merchants: map[string]entity.Merchant{
			"m1": {MerchantID: "m1", Name: "Kopi Ruang Tenang", Slug: "krt", Status: merchantStatus, PlanID: 3, IsActive: true},
		},
		menus: []entity.Menu{{MenuID: "x", Name: "Dashboard"}},
	}
	u, err := NewUsecase(config.Main{Auth: config.Auth{
		JWTSecret: "0123456789abcdef0123456789abcdef", AccessTokenTTL: 15 * time.Minute,
		RefreshTokenTTL: 24 * time.Hour, MaxFailedAttempts: 5, LockDuration: 15 * time.Minute,
	}}, repo, nil)
	if err != nil {
		t.Fatal(err)
	}
	clock := baseTime
	u.now = func() time.Time { return clock }
	return u, repo, &clock
}

func login(u usecase, email, password string) (entity.AuthSession, error) {
	return u.Login(context.Background(), entity.LoginReq{Email: email, Password: password, UserAgent: "test", IPAddress: "10.0.0.1"})
}

func TestNewUsecaseRejectsMissingSecret(t *testing.T) {
	if _, err := NewUsecase(config.Main{}, &fakeAuthRepo{}, nil); err == nil {
		t.Fatal("empty JWT secret must fail fast")
	}
}

func TestLoginSuccess(t *testing.T) {
	u, repo, _ := newTestUsecase(t, "ACTIVE")
	s, err := login(u, "  Ahmad@Kopi.ID ", testPassword) // email dinormalisasi
	if err != nil {
		t.Fatal(err)
	}
	if s.AccessToken == "" || s.RefreshToken == "" || s.TokenType != "Bearer" || s.ExpiresIn != 900 {
		t.Fatalf("incomplete session: %+v", s)
	}
	if s.User.UserID != "u1" || s.User.Role.Name != "owner" || s.Merchant == nil || s.Merchant.Slug != "krt" {
		t.Fatalf("unexpected profile: %+v", s)
	}
	if len(s.Menus) != 1 || len(s.Outlets) != 1 || !s.Outlets[0].IsCurrent {
		t.Fatalf("menus/outlets wrong: %+v", s)
	}
	if repo.menuPlan == nil || *repo.menuPlan != 3 {
		t.Fatal("menus must be filtered by the merchant plan")
	}
	// Hanya hash refresh token yang disimpan, bukan token aslinya.
	if len(repo.sessions) != 1 || repo.sessions[0].RefreshTokenHash != util.HashToken(s.RefreshToken) || repo.sessions[0].RefreshTokenHash == s.RefreshToken {
		t.Fatalf("session not stored correctly: %+v", repo.sessions)
	}
	if !s.RefreshExpiresAt.Equal(baseTime.Add(24 * time.Hour)) {
		t.Fatalf("refresh expiry wrong: %v", s.RefreshExpiresAt)
	}
	claims, err := u.ParseAccessToken(s.AccessToken)
	if err != nil || claims.UserID != "u1" || claims.MerchantID != "m1" || claims.Role != "owner" {
		t.Fatalf("access token claims wrong: %+v err=%v", claims, err)
	}
}

func TestLoginPlatformUserHasNoMerchant(t *testing.T) {
	u, repo, _ := newTestUsecase(t, "ACTIVE")
	s, err := login(u, "root@kasora.id", testPassword)
	if err != nil {
		t.Fatal(err)
	}
	if s.Merchant != nil || len(s.Outlets) != 0 {
		t.Fatalf("platform user must not have merchant/outlets: %+v", s)
	}
	if repo.menuPlan != nil {
		t.Fatal("platform user menus must not be filtered by plan")
	}
}

func TestLoginInvalidCredentialsAreIndistinguishable(t *testing.T) {
	u, _, _ := newTestUsecase(t, "ACTIVE")
	_, errWrongPw := login(u, testEmail, "nope")
	_, errNoUser := login(u, "ghost@kopi.id", "nope")
	if !errors.Is(errWrongPw, util.ErrInvalidCredentials) || !errors.Is(errNoUser, util.ErrInvalidCredentials) {
		t.Fatalf("want ErrInvalidCredentials for both, got %v / %v", errWrongPw, errNoUser)
	}
}

func TestLoginValidation(t *testing.T) {
	u, _, _ := newTestUsecase(t, "ACTIVE")
	for _, c := range []struct{ email, pw, field string }{
		{"", testPassword, "email"},
		{"not-an-email", testPassword, "email"},
		{"a@@b.id", testPassword, "email"},
		{testEmail, "", "password"},
	} {
		_, err := login(u, c.email, c.pw)
		var ve *util.ValidationError
		if !errors.As(err, &ve) || ve.Errors[0].Field != c.field {
			t.Errorf("%q/%q: want validation error on %s, got %v", c.email, c.pw, c.field, err)
		}
	}
	_, err := login(u, testEmail, string(make([]byte, util.MaxPasswordLength+1)))
	var ve *util.ValidationError
	if !errors.As(err, &ve) {
		t.Errorf("oversized password must fail validation, got %v", err)
	}
}

func TestLoginLocksAfterFiveFailures(t *testing.T) {
	u, repo, clock := newTestUsecase(t, "ACTIVE")
	for i := 1; i <= 4; i++ {
		if _, err := login(u, testEmail, "bad"); !errors.Is(err, util.ErrInvalidCredentials) {
			t.Fatalf("attempt %d: want invalid credentials, got %v", i, err)
		}
	}
	// Percobaan ke-5 mengunci akun.
	_, err := login(u, testEmail, "bad")
	var locked *util.LockedError
	if !errors.As(err, &locked) || !errors.Is(err, util.ErrAccountLocked) || locked.RetryAfter != 15*time.Minute {
		t.Fatalf("5th failure must lock for 15m, got %v", err)
	}
	// Selama terkunci, password benar pun ditolak.
	*clock = baseTime.Add(14 * time.Minute)
	_, err = login(u, testEmail, testPassword)
	if !errors.As(err, &locked) || locked.RetryAfter != time.Minute {
		t.Fatalf("correct password must be refused while locked (retry in 1m), got %v", err)
	}
	if len(repo.sessions) != 0 {
		t.Fatal("no session may be created while locked")
	}
	// Setelah 15 menit login benar berhasil dan hitungan di-reset.
	*clock = baseTime.Add(15*time.Minute + time.Second)
	if _, err := login(u, testEmail, testPassword); err != nil {
		t.Fatalf("login after lock expiry: %v", err)
	}
	if got := repo.users[testEmail]; got.FailedLoginAttempts != 0 || got.LockedUntil != nil {
		t.Fatalf("failures must be reset after success: %+v", got)
	}
}

func TestLoginCounterResetsAfterSuccess(t *testing.T) {
	u, repo, _ := newTestUsecase(t, "ACTIVE")
	for i := 0; i < 4; i++ {
		_, _ = login(u, testEmail, "bad")
	}
	if _, err := login(u, testEmail, testPassword); err != nil {
		t.Fatal(err)
	}
	if repo.users[testEmail].FailedLoginAttempts != 0 {
		t.Fatal("successful login must reset the failure counter")
	}
}

func TestLoginExpiredLockStartsFreshCount(t *testing.T) {
	u, repo, clock := newTestUsecase(t, "ACTIVE")
	for i := 0; i < 5; i++ {
		_, _ = login(u, testEmail, "bad")
	}
	*clock = baseTime.Add(16 * time.Minute)
	if _, err := login(u, testEmail, "bad"); !errors.Is(err, util.ErrInvalidCredentials) {
		t.Fatalf("first failure after lock expiry must be a normal failure, got %v", err)
	}
	if repo.users[testEmail].FailedLoginAttempts != 1 {
		t.Fatalf("count must restart from 1, got %d", repo.users[testEmail].FailedLoginAttempts)
	}
}

func TestLoginSuspendedMerchant(t *testing.T) {
	u, repo, _ := newTestUsecase(t, "SUSPENDED")
	if _, err := login(u, testEmail, testPassword); !errors.Is(err, util.ErrMerchantSuspended) {
		t.Fatalf("want ErrMerchantSuspended, got %v", err)
	}
	if len(repo.sessions) != 0 {
		t.Fatal("no session for suspended merchant")
	}
	// Password salah tetap tidak membocorkan status merchant.
	if _, err := login(u, testEmail, "bad"); !errors.Is(err, util.ErrInvalidCredentials) {
		t.Fatalf("wrong password must not reveal suspension, got %v", err)
	}
}

func TestRefreshRotatesToken(t *testing.T) {
	u, repo, _ := newTestUsecase(t, "ACTIVE")
	first, _ := login(u, testEmail, testPassword)

	second, err := u.Refresh(context.Background(), first.RefreshToken, entity.ClientMeta{})
	if err != nil {
		t.Fatal(err)
	}
	if second.RefreshToken == first.RefreshToken || second.AccessToken == "" || second.User.UserID != "u1" || len(second.Menus) != 1 {
		t.Fatalf("bad refreshed session: %+v", second)
	}
	if repo.sessions[0].RevokedAt == nil || repo.sessions[1].RevokedAt != nil {
		t.Fatal("old refresh token must be revoked and the new one active")
	}
}

func TestRefreshReuseRevokesAllSessions(t *testing.T) {
	u, repo, _ := newTestUsecase(t, "ACTIVE")
	first, _ := login(u, testEmail, testPassword)
	second, _ := u.Refresh(context.Background(), first.RefreshToken, entity.ClientMeta{})

	// Token lama dipakai lagi (dicuri): semua sesi dicabut, termasuk token baru.
	if _, err := u.Refresh(context.Background(), first.RefreshToken, entity.ClientMeta{}); !errors.Is(err, util.ErrRefreshInvalid) {
		t.Fatalf("want ErrRefreshInvalid, got %v", err)
	}
	for _, s := range repo.sessions {
		if s.RevokedAt == nil {
			t.Fatal("every session of the user must be revoked after reuse")
		}
	}
	if _, err := u.Refresh(context.Background(), second.RefreshToken, entity.ClientMeta{}); !errors.Is(err, util.ErrRefreshInvalid) {
		t.Fatalf("the newer token must be dead too, got %v", err)
	}
}

func TestRefreshRejectsBadTokens(t *testing.T) {
	u, repo, clock := newTestUsecase(t, "ACTIVE")
	s, _ := login(u, testEmail, testPassword)

	for name, token := range map[string]string{"empty": "", "unknown": "does-not-exist"} {
		if _, err := u.Refresh(context.Background(), token, entity.ClientMeta{}); !errors.Is(err, util.ErrRefreshInvalid) {
			t.Errorf("%s: want ErrRefreshInvalid, got %v", name, err)
		}
	}
	*clock = baseTime.Add(24*time.Hour + time.Second)
	if _, err := u.Refresh(context.Background(), s.RefreshToken, entity.ClientMeta{}); !errors.Is(err, util.ErrRefreshInvalid) {
		t.Errorf("expired: want ErrRefreshInvalid, got %v", err)
	}
	if repo.sessions[0].RevokedAt != nil {
		t.Error("an expired (not reused) token must not trigger revoke-all")
	}
}

func TestRefreshConcurrentUseCountsAsReuse(t *testing.T) {
	u, repo, _ := newTestUsecase(t, "ACTIVE")
	s, _ := login(u, testEmail, testPassword)
	repo.rotateErr = true // request lain sudah memutar token ini lebih dulu
	if _, err := u.Refresh(context.Background(), s.RefreshToken, entity.ClientMeta{}); !errors.Is(err, util.ErrRefreshInvalid) {
		t.Fatalf("want ErrRefreshInvalid, got %v", err)
	}
	if repo.sessions[0].RevokedAt == nil {
		t.Fatal("sessions must be revoked on a lost rotation race")
	}
}

func TestRefreshBlockedWhenMerchantSuspendedOrUserInactive(t *testing.T) {
	u, repo, _ := newTestUsecase(t, "ACTIVE")
	s, _ := login(u, testEmail, testPassword)

	m := repo.merchants["m1"]
	m.Status = "SUSPENDED"
	repo.merchants["m1"] = m
	if _, err := u.Refresh(context.Background(), s.RefreshToken, entity.ClientMeta{}); !errors.Is(err, util.ErrMerchantSuspended) {
		t.Fatalf("want ErrMerchantSuspended, got %v", err)
	}

	delete(repo.users, testEmail) // user dinonaktifkan
	if _, err := u.Refresh(context.Background(), s.RefreshToken, entity.ClientMeta{}); !errors.Is(err, util.ErrRefreshInvalid) {
		t.Fatalf("want ErrRefreshInvalid for inactive user, got %v", err)
	}
}

func TestLogout(t *testing.T) {
	u, repo, _ := newTestUsecase(t, "ACTIVE")
	s, _ := login(u, testEmail, testPassword)

	// User lain tidak boleh mencabut sesi orang lain.
	if err := u.Logout(context.Background(), "someone-else", s.RefreshToken); err != nil {
		t.Fatal(err)
	}
	if repo.sessions[0].RevokedAt != nil {
		t.Fatal("a user must not revoke another user's session")
	}

	if err := u.Logout(context.Background(), "u1", s.RefreshToken); err != nil {
		t.Fatal(err)
	}
	if repo.sessions[0].RevokedAt == nil {
		t.Fatal("own session must be revoked")
	}
	if _, err := u.Refresh(context.Background(), s.RefreshToken, entity.ClientMeta{}); !errors.Is(err, util.ErrRefreshInvalid) {
		t.Fatal("refresh must fail after logout")
	}

	// Idempoten: token kosong atau tidak dikenal tetap sukses.
	for _, tok := range []string{"", "unknown"} {
		if err := u.Logout(context.Background(), "u1", tok); err != nil {
			t.Errorf("logout with %q: %v", tok, err)
		}
	}
}

func TestTruncateKeepsValidUTF8(t *testing.T) {
	got := truncate("aé", 2) // "é" butuh 2 byte; terpotong di tengah
	if got != "a" {
		t.Fatalf("got %q", got)
	}
}
