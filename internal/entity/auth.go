package entity

import "time"

// User adalah baris users yang dipakai untuk login (staff, bukan customer).
type User struct {
	UserID              string
	Name                string
	Email               string
	Phone               string
	PasswordHash        string
	RoleID              int
	RoleName            string
	MerchantID          string // kosong untuk user platform (superadmin)
	MustChangePassword  bool
	FailedLoginAttempts int
	LockedUntil         *time.Time
}

// Merchant adalah merchant tempat user bekerja.
type Merchant struct {
	MerchantID string
	Name       string
	Slug       string
	Status     string
	PlanID     int
	IsBranch   bool
	IsActive   bool
}

// Menu adalah menu sidebar yang boleh diakses user.
type Menu struct {
	MenuID      string  `json:"menuId"`
	Name        string  `json:"name"`
	Description string  `json:"description"`
	Path        *string `json:"path"` // nil untuk grup tanpa halaman sendiri
	Icon        *string `json:"icon"`
	SortOrder   int     `json:"sortOrder"`
	ParentID    *string `json:"parentId"` // nil untuk menu tingkat atas
}

// Session adalah satu refresh token yang tersimpan (dalam bentuk hash).
type Session struct {
	SessionID        string
	UserID           string
	RefreshTokenHash string
	ExpiresAt        time.Time
	RevokedAt        *time.Time
	UserAgent        string
	IPAddress        string
}

// LoginReq adalah input login.
type LoginReq struct {
	Email     string `json:"email"`
	Password  string `json:"password"`
	UserAgent string `json:"-"`
	IPAddress string `json:"-"`
}

// ClientMeta adalah info klien yang dicatat pada sesi.
type ClientMeta struct {
	UserAgent string
	IPAddress string
}

type RoleInfo struct {
	RoleID int    `json:"roleId"`
	Name   string `json:"name"`
}

type UserInfo struct {
	UserID string   `json:"userId"`
	Name   string   `json:"name"`
	Email  string   `json:"email"`
	Phone  string   `json:"phone"`
	Role   RoleInfo `json:"role"`
}

type MerchantInfo struct {
	MerchantID string `json:"merchantId"`
	Name       string `json:"name"`
	Slug       string `json:"slug"`
	Status     string `json:"status"`
	PlanID     int    `json:"planId"`
	IsBranch   bool   `json:"isBranch"`
}

type OutletInfo struct {
	MerchantID string `json:"merchantId"`
	Name       string `json:"name"`
	IsCurrent  bool   `json:"isCurrent"`
}

// AuthSession adalah isi `data` pada response login dan refresh.
// RefreshToken dan RefreshExpiresAt tidak masuk JSON: handler menaruhnya di cookie.
type AuthSession struct {
	AccessToken        string        `json:"accessToken"`
	TokenType          string        `json:"tokenType"`
	ExpiresIn          int           `json:"expiresIn"`
	User               UserInfo      `json:"user"`
	Merchant           *MerchantInfo `json:"merchant"`
	Menus              []Menu        `json:"menus"`
	Outlets            []OutletInfo  `json:"outlets"`
	MustChangePassword bool          `json:"mustChangePassword"`

	RefreshToken     string    `json:"-"`
	RefreshExpiresAt time.Time `json:"-"`
}

// ChangePasswordReq adalah input POST /auth/change-password.
type ChangePasswordReq struct {
	CurrentPassword         string `json:"currentPassword"`
	NewPassword             string `json:"newPassword"`
	NewPasswordConfirmation string `json:"newPasswordConfirmation"`
}
