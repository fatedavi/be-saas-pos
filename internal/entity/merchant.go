package entity

import "time"

// PlatformMerchant adalah merchant seperti yang dilihat superadmin.
type PlatformMerchant struct {
	MerchantID         string     `json:"merchantId"`
	Name               string     `json:"name"`
	Slug               string     `json:"slug"`
	QueuePrefix        *string    `json:"queuePrefix"`
	PlanID             int        `json:"planId"`
	PlanName           string     `json:"planName"`
	Status             string     `json:"status"`
	StatusName         string     `json:"statusName"`
	CurrentPeriodStart *time.Time `json:"currentPeriodStart"`
	CurrentPeriodEnd   *time.Time `json:"currentPeriodEnd"`
	TemplateID         *int       `json:"templateId"`
	IsBranch           bool       `json:"isBranch"`
	MasterMerchantID   *string    `json:"masterMerchantId"`
	IsActive           bool       `json:"isActive"`
	OwnerEmail         *string    `json:"ownerEmail"`
	CreatedAt          time.Time  `json:"createdAt"`
}

// OwnerReq adalah data akun owner pertama saat merchant dibuat.
type OwnerReq struct {
	Name  string `json:"name"`
	Email string `json:"email"`
	Phone string `json:"phone"`
}

// CreateMerchantReq adalah input POST /platform/merchants.
type CreateMerchantReq struct {
	Name               string     `json:"name"`
	Slug               string     `json:"slug"`
	QueuePrefix        *string    `json:"queuePrefix"`
	PlanID             int        `json:"planId"`
	Status             string     `json:"status"`
	CurrentPeriodStart *time.Time `json:"currentPeriodStart"`
	CurrentPeriodEnd   *time.Time `json:"currentPeriodEnd"`
	TemplateID         *int       `json:"templateId"`
	IsBranch           bool       `json:"isBranch"`
	MasterMerchantID   *string    `json:"masterMerchantId"`
	Owner              OwnerReq   `json:"owner"`
}

// OwnerInfo adalah akun owner yang baru dibuat.
type OwnerInfo struct {
	UserID string   `json:"userId"`
	Name   string   `json:"name"`
	Email  string   `json:"email"`
	Phone  string   `json:"phone"`
	Role   RoleInfo `json:"role"`
}

// CreateMerchantResult adalah isi `data` response POST /platform/merchants.
// InitialPassword hanya tampil sekali dan tidak disimpan dalam bentuk asli.
type CreateMerchantResult struct {
	Merchant           PlatformMerchant `json:"merchant"`
	Owner              OwnerInfo        `json:"owner"`
	InitialPassword    string           `json:"initialPassword"`
	MustChangePassword bool             `json:"mustChangePassword"`
}

// UpdateMerchantReq adalah input PUT /platform/merchants/{id}.
// Field yang tidak dikirim (nil) tidak diubah. QueuePrefix "" menghapus prefix.
type UpdateMerchantReq struct {
	Name               *string    `json:"name"`
	Slug               *string    `json:"slug"` // hanya untuk menolak perubahan slug dengan pesan jelas
	QueuePrefix        *string    `json:"queuePrefix"`
	TemplateID         *int       `json:"templateId"`
	CurrentPeriodStart *time.Time `json:"currentPeriodStart"`
	CurrentPeriodEnd   *time.Time `json:"currentPeriodEnd"`
	IsActive           *bool      `json:"isActive"`
}

// ListMerchantsReq adalah filter GET /platform/merchants.
type ListMerchantsReq struct {
	Search   string
	Status   string
	PlanID   *int
	IsActive *bool
	// IncludeInactive menampilkan juga merchant nonaktif (soft delete); bawaan hanya yang aktif.
	// Diabaikan bila IsActive diisi.
	IncludeInactive bool
	Sort            string
	Page            int
	PerPage         int
}

type Pagination struct {
	Page     int `json:"page"`
	PerPage  int `json:"perPage"`
	Total    int `json:"total"`
	LastPage int `json:"lastPage"`
}

type PlatformMerchantPage struct {
	Items      []PlatformMerchant `json:"items"`
	Pagination Pagination         `json:"pagination"`
}

// NewMerchant adalah data yang sudah divalidasi untuk ditulis ke database.
type NewMerchant struct {
	Name               string
	Slug               string
	QueuePrefix        *string
	PlanID             int
	Status             string
	CurrentPeriodStart *time.Time
	CurrentPeriodEnd   *time.Time
	TemplateID         *int
	IsBranch           bool
	MasterMerchantID   *string
	OwnerName          string
	OwnerEmail         string
	OwnerPhone         string
	OwnerPasswordHash  string
}

// NewSuperadmin adalah data superadmin pertama.
type NewSuperadmin struct {
	Name         string
	Email        string
	PasswordHash string
}

// MerchantStatus adalah master data status merchant. Flag-nya menentukan perilaku BE.
type MerchantStatus struct {
	StatusCode         string `json:"statusCode"`
	Name               string `json:"name"`
	Description        string `json:"description"`
	AllowLogin         bool   `json:"allowLogin"`
	ShowPublic         bool   `json:"showPublic"`
	SelectableOnCreate bool   `json:"selectableOnCreate"`
	SortOrder          int    `json:"sortOrder"`
}

type MerchantStatusList struct {
	Items []MerchantStatus `json:"items"`
}

// TenantMerchant adalah identitas merchant milik user yang login (GET /merchant/info).
type TenantMerchant struct {
	MerchantID string `json:"merchantId"`
	Name       string `json:"name"`
	Slug       string `json:"slug"`
	Status     string `json:"status"`
	StatusName string `json:"statusName"`
	PlanID     int    `json:"planId"`
	PlanName   string `json:"planName"`
	IsBranch   bool   `json:"isBranch"`
}
