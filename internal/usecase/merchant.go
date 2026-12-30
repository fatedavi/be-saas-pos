package usecase

import (
	"context"
	"errors"
	"fmt"
	"math"
	"regexp"
	"strings"
	"time"

	"github.com/fatedavi/be-saas-pos/init/config"
	"github.com/fatedavi/be-saas-pos/internal/entity"
	"github.com/fatedavi/be-saas-pos/util"
)

const (
	roleSuperadmin = "superadmin"
	roleOwner      = "owner"

	maxNameLength        = 255
	initialPasswordLen   = 16
	minSuperadminPwdLen  = 12 // lantai khusus superadmin, di atas aturan password.min_length
	defaultPerPage       = 20
	maxPerPage           = 100
	defaultMerchantOrder = "-createdAt"
)

var (
	queuePrefixPattern = regexp.MustCompile(`^[A-Z0-9]{1,10}$`)
	phonePattern       = regexp.MustCompile(`^\+?[0-9]{6,20}$`)
	uuidPattern        = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

	allowedSorts = map[string]bool{"name": true, "-name": true, "createdAt": true, "-createdAt": true}
)

// IsValidUUID dipakai handler untuk menolak ID yang bukan UUID sebelum menyentuh database.
func IsValidUUID(s string) bool { return uuidPattern.MatchString(s) }

// CreateMerchant membuat merchant dan akun owner pertamanya dalam satu transaksi.
// Hanya superadmin; slug harus unik, huruf kecil, dan tanpa spasi.
func (u usecase) CreateMerchant(ctx context.Context, actor util.AccessClaims, req entity.CreateMerchantReq) (entity.CreateMerchantResult, error) {
	if err := requireSuperadmin(actor); err != nil {
		return entity.CreateMerchantResult{}, err
	}

	statuses, err := u.statuses.get(ctx)
	if err != nil {
		return entity.CreateMerchantResult{}, fmt.Errorf("load merchant statuses: %w", err)
	}

	var errs []util.FieldError
	add := func(field, msg string) { errs = append(errs, util.FieldError{Field: field, Message: msg}) }

	name := strings.TrimSpace(req.Name)
	if name == "" || len(name) > maxNameLength {
		add("name", "must be 1-255 characters")
	}
	if msg := u.rules.Slug(ctx).Validate(req.Slug); msg != "" {
		add("slug", msg)
	}
	prefix, msg := normalizeQueuePrefix(req.QueuePrefix)
	if msg != "" {
		add("queuePrefix", msg)
	}
	status := strings.ToUpper(strings.TrimSpace(req.Status))
	selectable := statuses.selectableOnCreate()
	if status == "" && len(selectable) > 0 {
		status = selectable[0] // status pertama menurut sort_order
	}
	if !contains(selectable, status) {
		add("status", "must be one of "+strings.Join(selectable, ", "))
	}
	if req.PlanID <= 0 {
		add("planId", "is required")
	}
	if msg := validatePeriod(req.CurrentPeriodStart, req.CurrentPeriodEnd); msg != "" {
		add("currentPeriodEnd", msg)
	}
	if req.TemplateID != nil && *req.TemplateID <= 0 {
		add("templateId", "must be positive")
	}

	switch {
	case req.IsBranch && (req.MasterMerchantID == nil || !IsValidUUID(*req.MasterMerchantID)):
		add("masterMerchantId", "is required for a branch and must be a valid id")
	case !req.IsBranch && req.MasterMerchantID != nil:
		add("masterMerchantId", "must be empty unless isBranch is true")
	}

	ownerName := strings.TrimSpace(req.Owner.Name)
	if ownerName == "" || len(ownerName) > maxNameLength {
		add("owner.name", "must be 1-255 characters")
	}
	ownerEmail := strings.ToLower(strings.TrimSpace(req.Owner.Email))
	if !validEmail(ownerEmail) {
		add("owner.email", "must be a valid email address")
	}
	ownerPhone := strings.NewReplacer(" ", "", "-", "").Replace(req.Owner.Phone)
	if ownerPhone != "" && !phonePattern.MatchString(ownerPhone) {
		add("owner.phone", "must be 6-20 digits, optionally starting with +")
	}
	if len(errs) > 0 {
		return entity.CreateMerchantResult{}, &util.ValidationError{Errors: errs}
	}

	// Pemeriksaan yang butuh database. Hasilnya dikumpulkan sebagai error validasi.
	if ok, err := u.merchants.PlanExists(ctx, req.PlanID); err != nil {
		return entity.CreateMerchantResult{}, fmt.Errorf("check plan: %w", err)
	} else if !ok {
		add("planId", "plan not found")
	}
	if req.IsBranch {
		master, err := u.merchants.GetPlatformMerchant(ctx, *req.MasterMerchantID)
		switch {
		case errors.Is(err, util.ErrResourceNotFound):
			add("masterMerchantId", "merchant not found")
		case err != nil:
			return entity.CreateMerchantResult{}, fmt.Errorf("get master merchant: %w", err)
		case master.IsBranch || !master.IsActive:
			add("masterMerchantId", "must be an active head merchant, not a branch")
		}
	}
	if len(errs) > 0 {
		return entity.CreateMerchantResult{}, &util.ValidationError{Errors: errs}
	}

	password, err := util.RandomPassword(initialPasswordLen)
	if err != nil {
		return entity.CreateMerchantResult{}, err
	}
	hash, err := util.HashPassword(password)
	if err != nil {
		return entity.CreateMerchantResult{}, fmt.Errorf("hash password: %w", err)
	}

	merchant, owner, err := u.merchants.CreateMerchantWithOwner(ctx, entity.NewMerchant{
		Name: name, Slug: req.Slug, QueuePrefix: prefix, PlanID: req.PlanID,
		Status: status, CurrentPeriodStart: req.CurrentPeriodStart, CurrentPeriodEnd: req.CurrentPeriodEnd,
		TemplateID: req.TemplateID, IsBranch: req.IsBranch, MasterMerchantID: req.MasterMerchantID,
		OwnerName: ownerName, OwnerEmail: ownerEmail, OwnerPhone: ownerPhone, OwnerPasswordHash: hash,
	})
	if err != nil {
		return entity.CreateMerchantResult{}, err // ErrSlugExists, ErrEmailExists, ValidationError diteruskan apa adanya
	}
	u.record(ctx, entity.AuditEntry{
		UserID: actor.UserID, MerchantID: merchant.MerchantID, Action: auditMerchantCreated,
		TargetType: targetMerchant, TargetID: merchant.MerchantID,
		Detail: map[string]any{"name": merchant.Name, "slug": merchant.Slug, "planId": merchant.PlanID,
			"status": merchant.Status, "ownerUserId": owner.UserID},
	})
	return entity.CreateMerchantResult{
		Merchant: merchant, Owner: owner, InitialPassword: password, MustChangePassword: true,
	}, nil
}

// GetMerchant mengambil satu merchant.
func (u usecase) GetMerchant(ctx context.Context, actor util.AccessClaims, merchantID string) (entity.PlatformMerchant, error) {
	if err := requireSuperadmin(actor); err != nil {
		return entity.PlatformMerchant{}, err
	}
	if !IsValidUUID(merchantID) {
		return entity.PlatformMerchant{}, util.ErrResourceNotFound
	}
	return u.merchants.GetPlatformMerchant(ctx, merchantID)
}

// ListMerchants mengembalikan daftar merchant dengan filter dan paginasi.
func (u usecase) ListMerchants(ctx context.Context, actor util.AccessClaims, req entity.ListMerchantsReq) (entity.PlatformMerchantPage, error) {
	if err := requireSuperadmin(actor); err != nil {
		return entity.PlatformMerchantPage{}, err
	}
	var errs []util.FieldError
	if req.Page == 0 {
		req.Page = 1
	}
	if req.PerPage == 0 {
		req.PerPage = defaultPerPage
	}
	if req.Page < 1 || req.Page > 1_000_000 {
		errs = append(errs, util.FieldError{Field: "page", Message: "must be >= 1"})
	}
	if req.PerPage < 1 || req.PerPage > maxPerPage {
		errs = append(errs, util.FieldError{Field: "perPage", Message: "must be between 1 and 100"})
	}
	if req.Sort == "" {
		req.Sort = defaultMerchantOrder
	}
	if !allowedSorts[req.Sort] {
		errs = append(errs, util.FieldError{Field: "sort", Message: "must be one of name, -name, createdAt, -createdAt"})
	}
	req.Status = strings.ToUpper(strings.TrimSpace(req.Status))
	if req.Status != "" {
		statuses, err := u.statuses.get(ctx)
		if err != nil {
			return entity.PlatformMerchantPage{}, fmt.Errorf("load merchant statuses: %w", err)
		}
		if _, known := statuses.byCode[req.Status]; !known {
			errs = append(errs, util.FieldError{Field: "status", Message: "unknown status"})
		}
	}
	req.Search = strings.TrimSpace(req.Search)
	if len(req.Search) > maxNameLength {
		errs = append(errs, util.FieldError{Field: "search", Message: "is too long"})
	}
	if len(errs) > 0 {
		return entity.PlatformMerchantPage{}, &util.ValidationError{Errors: errs}
	}

	items, total, err := u.merchants.ListPlatformMerchants(ctx, req)
	if err != nil {
		return entity.PlatformMerchantPage{}, fmt.Errorf("list merchants: %w", err)
	}
	if items == nil {
		items = []entity.PlatformMerchant{}
	}
	return entity.PlatformMerchantPage{
		Items: items,
		Pagination: entity.Pagination{
			Page: req.Page, PerPage: req.PerPage, Total: total,
			LastPage: int(math.Ceil(float64(total) / float64(req.PerPage))),
		},
	}, nil
}

// UpdateMerchant mengubah field merchant yang boleh diubah. Slug tidak bisa diubah
// (sudah dipakai di QR dan URL publik).
func (u usecase) UpdateMerchant(ctx context.Context, actor util.AccessClaims, merchantID string, req entity.UpdateMerchantReq) (entity.PlatformMerchant, error) {
	if err := requireSuperadmin(actor); err != nil {
		return entity.PlatformMerchant{}, err
	}
	if !IsValidUUID(merchantID) {
		return entity.PlatformMerchant{}, util.ErrResourceNotFound
	}
	current, err := u.merchants.GetPlatformMerchant(ctx, merchantID)
	if err != nil {
		return entity.PlatformMerchant{}, err
	}

	before := current
	var errs []util.FieldError
	add := func(field, msg string) { errs = append(errs, util.FieldError{Field: field, Message: msg}) }

	if req.Slug != nil && *req.Slug != current.Slug {
		add("slug", "cannot be changed")
	}
	if req.Name != nil {
		name := strings.TrimSpace(*req.Name)
		if name == "" || len(name) > maxNameLength {
			add("name", "must be 1-255 characters")
		}
		current.Name = name
	}
	if req.QueuePrefix != nil {
		prefix, msg := normalizeQueuePrefix(req.QueuePrefix)
		if msg != "" {
			add("queuePrefix", msg)
		}
		current.QueuePrefix = prefix
	}
	if req.TemplateID != nil {
		if *req.TemplateID <= 0 {
			add("templateId", "must be positive")
		}
		current.TemplateID = req.TemplateID
	}
	if req.CurrentPeriodStart != nil {
		current.CurrentPeriodStart = req.CurrentPeriodStart
	}
	if req.CurrentPeriodEnd != nil {
		current.CurrentPeriodEnd = req.CurrentPeriodEnd
	}
	if msg := validatePeriod(current.CurrentPeriodStart, current.CurrentPeriodEnd); msg != "" {
		add("currentPeriodEnd", msg)
	}
	if req.IsActive != nil {
		current.IsActive = *req.IsActive
	}
	if len(errs) > 0 {
		return entity.PlatformMerchant{}, &util.ValidationError{Errors: errs}
	}
	updated, err := u.merchants.UpdateMerchant(ctx, current)
	if err != nil {
		return entity.PlatformMerchant{}, err
	}
	u.recordMerchantChange(ctx, actor, before, updated)
	return updated, nil
}

// recordMerchantChange mencatat perubahan merchant beserta nilai sebelum/sesudah tiap field yang berubah.
// Perubahan isActive dicatat sebagai aksi tersendiri (nonaktif/aktif kembali).
func (u usecase) recordMerchantChange(ctx context.Context, actor util.AccessClaims, before, after entity.PlatformMerchant) {
	changes := map[string]any{}
	diff := func(field string, from, to any) {
		if fmt.Sprint(from) != fmt.Sprint(to) {
			changes[field] = map[string]any{"from": from, "to": to}
		}
	}
	diff("name", before.Name, after.Name)
	diff("queuePrefix", derefString(before.QueuePrefix), derefString(after.QueuePrefix))
	diff("templateId", derefInt(before.TemplateID), derefInt(after.TemplateID))
	diff("currentPeriodStart", derefTime(before.CurrentPeriodStart), derefTime(after.CurrentPeriodStart))
	diff("currentPeriodEnd", derefTime(before.CurrentPeriodEnd), derefTime(after.CurrentPeriodEnd))

	action := auditMerchantUpdated
	switch {
	case before.IsActive && !after.IsActive:
		action = auditMerchantDeactived
	case !before.IsActive && after.IsActive:
		action = auditMerchantReactived
	case len(changes) == 0:
		return // tidak ada yang berubah (mis. nonaktifkan merchant yang sudah nonaktif)
	}
	u.record(ctx, entity.AuditEntry{
		UserID: actor.UserID, MerchantID: after.MerchantID, Action: action,
		TargetType: targetMerchant, TargetID: after.MerchantID,
		Detail: changesDetail(changes),
	})
}

// changesDetail membungkus perubahan; nil bila tidak ada (mis. nonaktifkan tanpa mengubah field lain).
func changesDetail(changes map[string]any) map[string]any {
	if len(changes) == 0 {
		return nil
	}
	return map[string]any{"changes": changes}
}

func derefString(p *string) any {
	if p == nil {
		return nil
	}
	return *p
}

func derefInt(p *int) any {
	if p == nil {
		return nil
	}
	return *p
}

func derefTime(p *time.Time) any {
	if p == nil {
		return nil
	}
	return p.UTC().Format(time.RFC3339)
}

// DeactivateMerchant menonaktifkan merchant (soft delete): user-nya tidak bisa login dan
// semua sesinya dicabut. Data tidak dihapus. Idempoten.
func (u usecase) DeactivateMerchant(ctx context.Context, actor util.AccessClaims, merchantID string) error {
	inactive := false
	_, err := u.UpdateMerchant(ctx, actor, merchantID, entity.UpdateMerchantReq{IsActive: &inactive})
	return err
}

// ListMerchantStatuses mengembalikan master status merchant (untuk dropdown dan filter).
func (u usecase) ListMerchantStatuses(ctx context.Context, actor util.AccessClaims) (entity.MerchantStatusList, error) {
	if err := requireSuperadmin(actor); err != nil {
		return entity.MerchantStatusList{}, err
	}
	statuses, err := u.statuses.get(ctx)
	if err != nil {
		return entity.MerchantStatusList{}, fmt.Errorf("load merchant statuses: %w", err)
	}
	items := statuses.list
	if items == nil {
		items = []entity.MerchantStatus{}
	}
	return entity.MerchantStatusList{Items: items}, nil
}

// selectableOnCreate mengembalikan kode status yang boleh dipilih saat membuat merchant, urut sort_order.
func (s statusSet) selectableOnCreate() []string {
	var codes []string
	for _, st := range s.list {
		if st.SelectableOnCreate {
			codes = append(codes, st.StatusCode)
		}
	}
	return codes
}

func contains(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

func requireSuperadmin(actor util.AccessClaims) error {
	if actor.Role != roleSuperadmin {
		return util.ErrForbidden
	}
	return nil
}

// normalizeQueuePrefix: nil atau "" berarti tanpa prefix. Huruf kecil diubah menjadi besar.
func normalizeQueuePrefix(p *string) (*string, string) {
	if p == nil {
		return nil, ""
	}
	v := strings.ToUpper(strings.TrimSpace(*p))
	if v == "" {
		return nil, ""
	}
	if !queuePrefixPattern.MatchString(v) {
		return nil, "must be 1-10 letters or digits"
	}
	return &v, ""
}

func validatePeriod(start, end *time.Time) string {
	if start != nil && end != nil && !end.After(*start) {
		return "must be after currentPeriodStart"
	}
	return ""
}

func validEmail(email string) bool {
	at := strings.IndexByte(email, '@')
	return email != "" && len(email) <= maxEmailLength && at > 0 && at < len(email)-1 &&
		strings.Count(email, "@") == 1 && !strings.ContainsAny(email, " \t\r\n")
}

// EnsureSuperadmin membuat superadmin pertama dari SUPERADMIN_EMAIL/SUPERADMIN_PASSWORD
// bila belum ada superadmin. Tidak melakukan apa pun bila env kosong atau superadmin sudah ada.
// Password tidak pernah dicatat di log.
func EnsureSuperadmin(ctx context.Context, cfg config.Superadmin, repo superadminRepository, rules *Rules) (bool, error) {
	if cfg.Email == "" && cfg.Password == "" {
		return false, nil
	}
	email := strings.ToLower(strings.TrimSpace(cfg.Email))
	name := strings.TrimSpace(cfg.Name)
	policy := rules.Password(ctx)
	minLen := max(policy.MinLength, minSuperadminPwdLen)
	switch {
	case cfg.Email == "" || cfg.Password == "":
		return false, errors.New("SUPERADMIN_EMAIL and SUPERADMIN_PASSWORD must be set together")
	case !validEmail(email):
		return false, errors.New("SUPERADMIN_EMAIL is not a valid email address")
	case len(cfg.Password) < minLen || len(cfg.Password) > policy.MaxLength:
		return false, fmt.Errorf("SUPERADMIN_PASSWORD must be %d-%d characters", minLen, policy.MaxLength)
	case name == "" || len(name) > maxNameLength:
		return false, errors.New("SUPERADMIN_NAME must be 1-255 characters")
	}
	hash, err := util.HashPassword(cfg.Password)
	if err != nil {
		return false, fmt.Errorf("hash superadmin password: %w", err)
	}
	return repo.CreateSuperadminIfNone(ctx, entity.NewSuperadmin{Name: name, Email: email, PasswordHash: hash})
}
