package usecase

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/fatedavi/be-saas-pos/init/config"
	"github.com/fatedavi/be-saas-pos/internal/entity"
	"github.com/fatedavi/be-saas-pos/util"
)

const headID = "7c9e6679-7425-40de-944b-e07fc1f90ae7"

type fakeMerchantRepo struct {
	plans      map[int]bool
	merchants  map[string]entity.PlatformMerchant
	created    *entity.NewMerchant
	createErr  error
	updated    *entity.PlatformMerchant
	listReq    entity.ListMerchantsReq
	listTotal  int
	tenantSeen []string
}

func (f *fakeMerchantRepo) PlanExists(_ context.Context, id int) (bool, error) {
	return f.plans[id], nil
}
func (f *fakeMerchantRepo) CreateMerchantWithOwner(_ context.Context, n entity.NewMerchant) (entity.PlatformMerchant, entity.OwnerInfo, error) {
	if f.createErr != nil {
		return entity.PlatformMerchant{}, entity.OwnerInfo{}, f.createErr
	}
	f.created = &n
	return entity.PlatformMerchant{MerchantID: "new-id", Name: n.Name, Slug: n.Slug, QueuePrefix: n.QueuePrefix, Status: n.Status, IsActive: true},
		entity.OwnerInfo{UserID: "owner-id", Name: n.OwnerName, Email: n.OwnerEmail, Phone: n.OwnerPhone, Role: entity.RoleInfo{RoleID: 2, Name: "owner"}}, nil
}
func (f *fakeMerchantRepo) GetPlatformMerchant(_ context.Context, id string) (entity.PlatformMerchant, error) {
	if m, ok := f.merchants[id]; ok {
		return m, nil
	}
	return entity.PlatformMerchant{}, util.ErrResourceNotFound
}
func (f *fakeMerchantRepo) ListPlatformMerchants(_ context.Context, r entity.ListMerchantsReq) ([]entity.PlatformMerchant, int, error) {
	f.listReq = r
	return nil, f.listTotal, nil
}

// GetTenantMerchant meniru repository asli: membaca tenant dari context, bukan dari argumen.
func (f *fakeMerchantRepo) GetTenantMerchant(ctx context.Context) (entity.TenantMerchant, error) {
	id := util.TenantFrom(ctx)
	if id == "" {
		return entity.TenantMerchant{}, util.ErrForbidden
	}
	f.tenantSeen = append(f.tenantSeen, id)
	m, ok := f.merchants[id]
	if !ok {
		return entity.TenantMerchant{}, util.ErrResourceNotFound
	}
	return entity.TenantMerchant{MerchantID: m.MerchantID, Name: m.Name, Slug: m.Slug, Status: m.Status}, nil
}
func (f *fakeMerchantRepo) UpdateMerchant(_ context.Context, m entity.PlatformMerchant) (entity.PlatformMerchant, error) {
	f.updated = &m
	f.merchants[m.MerchantID] = m
	return m, nil
}

var (
	admin   = util.AccessClaims{UserID: "root", Role: "superadmin"}
	cashier = util.AccessClaims{UserID: "c1", MerchantID: "m1", Role: "cashier"}
	owner   = util.AccessClaims{UserID: "o1", MerchantID: "m1", Role: "owner"}
)

func newMerchantUsecase(t *testing.T) (usecase, *fakeMerchantRepo) {
	t.Helper()
	repo := &fakeMerchantRepo{
		plans: map[int]bool{1: true},
		merchants: map[string]entity.PlatformMerchant{
			headID: {MerchantID: headID, Name: "Pusat", Slug: "pusat", PlanID: 1, Status: "ACTIVE", IsActive: true},
		},
	}
	u, err := NewUsecase(config.Main{Auth: config.Auth{JWTSecret: "0123456789abcdef0123456789abcdef", AccessTokenTTL: time.Minute}}, &fakeAuthRepo{}, repo, newFakeConfig(), &fakeAuditRepo{})
	if err != nil {
		t.Fatal(err)
	}
	return u, repo
}

func validCreate() entity.CreateMerchantReq {
	return entity.CreateMerchantReq{
		Name: "Kopi Ruang Tenang", Slug: "krt-senopati", PlanID: 1,
		Owner: entity.OwnerReq{Name: "Ahmad", Email: "Ahmad@Kopi.Test", Phone: "0812-3456 7890"},
	}
}

func fieldsOf(err error) map[string]bool {
	var ve *util.ValidationError
	out := map[string]bool{}
	if errors.As(err, &ve) {
		for _, f := range ve.Errors {
			out[f.Field] = true
		}
	}
	return out
}

func TestValidateSlug(t *testing.T) {
	valid := []string{"krt-senopati", "kopi123", "a1b", "kopi-ruang-tenang-2", "123", strings.Repeat("a", 50)}
	invalid := map[string]string{
		"":                      "required",
		"ab":                    "too short",
		strings.Repeat("a", 51): "too long",
		"Kopi":                  "uppercase",
		"kopi senopati":         "space",
		" kopi":                 "leading space",
		"kopi\tsenopati":        "tab",
		"-kopi":                 "leading hyphen",
		"kopi-":                 "trailing hyphen",
		"kopi--senopati":        "double hyphen",
		"kopi_senopati":         "underscore",
		"kopi.senopati":         "dot",
		"kopi/../x":             "path chars",
		"kopí":                  "non-ascii",
		"api":                   "reserved",
		"admin":                 "reserved",
		"public":                "reserved",
	}
	for _, s := range valid {
		if msg := defaultSlugRule().Validate(s); msg != "" {
			t.Errorf("slug %q should be valid, got %q", s, msg)
		}
	}
	for s, why := range invalid {
		if defaultSlugRule().Validate(s) == "" {
			t.Errorf("slug %q (%s) should be rejected", s, why)
		}
	}
}

func TestCreateMerchantSuccess(t *testing.T) {
	u, repo := newMerchantUsecase(t)
	req := validCreate()
	prefix := " a "
	req.QueuePrefix = &prefix

	res, err := u.CreateMerchant(context.Background(), admin, req)
	if err != nil {
		t.Fatal(err)
	}
	c := repo.created
	if c.Status != "TRIAL" || c.OwnerEmail != "ahmad@kopi.test" || c.OwnerPhone != "081234567890" {
		t.Fatalf("normalization wrong: %+v", c)
	}
	if c.QueuePrefix == nil || *c.QueuePrefix != "A" {
		t.Fatalf("queue prefix must be uppercased: %v", c.QueuePrefix)
	}
	if len(res.InitialPassword) != 16 || !res.MustChangePassword {
		t.Fatalf("initial password / flag wrong: %+v", res)
	}
	ok, err := util.VerifyPassword(res.InitialPassword, c.OwnerPasswordHash)
	if err != nil || !ok {
		t.Fatal("stored hash must match the returned initial password")
	}
	if c.OwnerPasswordHash == res.InitialPassword || strings.Contains(c.OwnerPasswordHash, res.InitialPassword) {
		t.Fatal("password must not be stored in plaintext")
	}
}

func TestCreateMerchantTemporaryPasswordsDiffer(t *testing.T) {
	u, _ := newMerchantUsecase(t)
	a, _ := u.CreateMerchant(context.Background(), admin, validCreate())
	b, _ := u.CreateMerchant(context.Background(), admin, validCreate())
	if a.InitialPassword == b.InitialPassword {
		t.Fatal("each merchant needs its own random password")
	}
}

func TestCreateMerchantForbiddenForOtherRoles(t *testing.T) {
	u, repo := newMerchantUsecase(t)
	for _, actor := range []util.AccessClaims{cashier, owner, {}} {
		if _, err := u.CreateMerchant(context.Background(), actor, validCreate()); !errors.Is(err, util.ErrForbidden) {
			t.Errorf("role %q: want ErrForbidden, got %v", actor.Role, err)
		}
	}
	if repo.created != nil {
		t.Fatal("nothing may be written for a non-superadmin")
	}
	if _, err := u.GetMerchant(context.Background(), owner, headID); !errors.Is(err, util.ErrForbidden) {
		t.Errorf("get: %v", err)
	}
	if _, err := u.ListMerchants(context.Background(), owner, entity.ListMerchantsReq{}); !errors.Is(err, util.ErrForbidden) {
		t.Errorf("list: %v", err)
	}
	if _, err := u.UpdateMerchant(context.Background(), owner, headID, entity.UpdateMerchantReq{}); !errors.Is(err, util.ErrForbidden) {
		t.Errorf("update: %v", err)
	}
	if err := u.DeactivateMerchant(context.Background(), owner, headID); !errors.Is(err, util.ErrForbidden) {
		t.Errorf("deactivate: %v", err)
	}
}

func TestCreateMerchantRejectsDuplicateSlugFromDatabase(t *testing.T) {
	u, repo := newMerchantUsecase(t)
	repo.createErr = util.ErrSlugExists // unique constraint merchants_slug_key
	if _, err := u.CreateMerchant(context.Background(), admin, validCreate()); !errors.Is(err, util.ErrSlugExists) {
		t.Fatalf("want ErrSlugExists, got %v", err)
	}
	repo.createErr = util.ErrEmailExists
	if _, err := u.CreateMerchant(context.Background(), admin, validCreate()); !errors.Is(err, util.ErrEmailExists) {
		t.Fatalf("want ErrEmailExists, got %v", err)
	}
}

func TestCreateMerchantValidation(t *testing.T) {
	u, repo := newMerchantUsecase(t)
	cases := map[string]struct {
		mutate func(*entity.CreateMerchantReq)
		field  string
	}{
		"uppercase slug":  {func(r *entity.CreateMerchantReq) { r.Slug = "Krt-Senopati" }, "slug"},
		"slug with space": {func(r *entity.CreateMerchantReq) { r.Slug = "krt senopati" }, "slug"},
		"empty name":      {func(r *entity.CreateMerchantReq) { r.Name = "  " }, "name"},
		"bad status":      {func(r *entity.CreateMerchantReq) { r.Status = "SUSPENDED" }, "status"},
		"no plan":         {func(r *entity.CreateMerchantReq) { r.PlanID = 0 }, "planId"},
		"unknown plan":    {func(r *entity.CreateMerchantReq) { r.PlanID = 99 }, "planId"},
		"bad prefix":      {func(r *entity.CreateMerchantReq) { p := "a-b"; r.QueuePrefix = &p }, "queuePrefix"},
		"owner email":     {func(r *entity.CreateMerchantReq) { r.Owner.Email = "bukan-email" }, "owner.email"},
		"owner name":      {func(r *entity.CreateMerchantReq) { r.Owner.Name = "" }, "owner.name"},
		"owner phone":     {func(r *entity.CreateMerchantReq) { r.Owner.Phone = "abc" }, "owner.phone"},
		"period reversed": {func(r *entity.CreateMerchantReq) {
			s := time.Now()
			e := s.Add(-time.Hour)
			r.CurrentPeriodStart, r.CurrentPeriodEnd = &s, &e
		}, "currentPeriodEnd"},
		"branch without master": {func(r *entity.CreateMerchantReq) { r.IsBranch = true }, "masterMerchantId"},
		"master without branch": {func(r *entity.CreateMerchantReq) { m := headID; r.MasterMerchantID = &m }, "masterMerchantId"},
		"master not found": {func(r *entity.CreateMerchantReq) {
			m := "11111111-1111-4111-8111-111111111111"
			r.IsBranch, r.MasterMerchantID = true, &m
		}, "masterMerchantId"},
	}
	for name, c := range cases {
		req := validCreate()
		c.mutate(&req)
		_, err := u.CreateMerchant(context.Background(), admin, req)
		if !fieldsOf(err)[c.field] {
			t.Errorf("%s: want validation error on %q, got %v", name, c.field, err)
		}
	}
	if repo.created != nil {
		t.Fatal("invalid input must never reach the repository")
	}

	// Cabang yang valid dan merchant pusat yang berupa cabang.
	req := validCreate()
	m := headID
	req.IsBranch, req.MasterMerchantID = true, &m
	if _, err := u.CreateMerchant(context.Background(), admin, req); err != nil {
		t.Fatalf("valid branch: %v", err)
	}
	branch := repo.merchants[headID]
	branch.IsBranch = true
	repo.merchants[headID] = branch
	if _, err := u.CreateMerchant(context.Background(), admin, req); !fieldsOf(err)["masterMerchantId"] {
		t.Fatalf("a branch cannot be a master: %v", err)
	}
}

func TestUpdateMerchant(t *testing.T) {
	u, repo := newMerchantUsecase(t)
	ctx := context.Background()

	if _, err := u.UpdateMerchant(ctx, admin, headID, entity.UpdateMerchantReq{Slug: ptr("slug-baru")}); !fieldsOf(err)["slug"] {
		t.Fatalf("changing slug must be rejected, got %v", err)
	}
	if repo.updated != nil {
		t.Fatal("rejected update must not write")
	}
	// Mengirim slug yang sama tidak masalah.
	if _, err := u.UpdateMerchant(ctx, admin, headID, entity.UpdateMerchantReq{Slug: ptr("pusat"), Name: ptr("  Pusat Baru ")}); err != nil {
		t.Fatal(err)
	}
	if repo.updated.Name != "Pusat Baru" || repo.updated.Slug != "pusat" {
		t.Fatalf("updated: %+v", repo.updated)
	}

	// Prefix diisi lalu dihapus dengan "".
	if _, err := u.UpdateMerchant(ctx, admin, headID, entity.UpdateMerchantReq{QueuePrefix: ptr("b")}); err != nil || *repo.updated.QueuePrefix != "B" {
		t.Fatalf("prefix set: %v %+v", err, repo.updated)
	}
	if _, err := u.UpdateMerchant(ctx, admin, headID, entity.UpdateMerchantReq{QueuePrefix: ptr("")}); err != nil || repo.updated.QueuePrefix != nil {
		t.Fatalf("prefix clear: %v %+v", err, repo.updated)
	}

	if _, err := u.UpdateMerchant(ctx, admin, headID, entity.UpdateMerchantReq{Name: ptr("")}); !fieldsOf(err)["name"] {
		t.Fatalf("empty name: %v", err)
	}
	for _, id := range []string{"bukan-uuid", "11111111-1111-4111-8111-111111111111"} {
		if _, err := u.UpdateMerchant(ctx, admin, id, entity.UpdateMerchantReq{}); !errors.Is(err, util.ErrResourceNotFound) {
			t.Errorf("id %q: want not found, got %v", id, err)
		}
	}
}

func TestDeactivateAndReactivateMerchant(t *testing.T) {
	u, repo := newMerchantUsecase(t)
	ctx := context.Background()

	if err := u.DeactivateMerchant(ctx, admin, headID); err != nil {
		t.Fatal(err)
	}
	if repo.updated.IsActive {
		t.Fatal("merchant must be deactivated")
	}
	if err := u.DeactivateMerchant(ctx, admin, headID); err != nil {
		t.Fatalf("deactivate must be idempotent: %v", err)
	}
	if err := u.DeactivateMerchant(ctx, admin, "bukan-uuid"); !errors.Is(err, util.ErrResourceNotFound) {
		t.Fatalf("bad id: %v", err)
	}
	if _, err := u.UpdateMerchant(ctx, admin, headID, entity.UpdateMerchantReq{IsActive: ptr(true)}); err != nil || !repo.updated.IsActive {
		t.Fatalf("reactivate: %v", err)
	}
}

func TestListMerchants(t *testing.T) {
	u, repo := newMerchantUsecase(t)
	repo.listTotal = 45
	page, err := u.ListMerchants(context.Background(), admin, entity.ListMerchantsReq{Status: "active"})
	if err != nil {
		t.Fatal(err)
	}
	if repo.listReq.Page != 1 || repo.listReq.PerPage != 20 || repo.listReq.Sort != "-createdAt" || repo.listReq.Status != "ACTIVE" {
		t.Fatalf("defaults wrong: %+v", repo.listReq)
	}
	if page.Pagination.Total != 45 || page.Pagination.LastPage != 3 || page.Items == nil {
		t.Fatalf("pagination: %+v", page)
	}
	for name, req := range map[string]entity.ListMerchantsReq{
		"perPage 101": {PerPage: 101}, "page -1": {Page: -1}, "sort injection": {Sort: "name; DROP TABLE users"},
		"bad status": {Status: "DELETED"},
	} {
		if _, err := u.ListMerchants(context.Background(), admin, req); err == nil {
			t.Errorf("%s must be rejected", name)
		}
	}
}

type fakeSuperadminRepo struct {
	exists  bool
	created *entity.NewSuperadmin
}

func (f *fakeSuperadminRepo) CreateSuperadminIfNone(_ context.Context, s entity.NewSuperadmin) (bool, error) {
	if f.exists {
		return false, nil
	}
	f.created = &s
	return true, nil
}

func TestEnsureSuperadmin(t *testing.T) {
	ctx := context.Background()
	good := config.Superadmin{Name: "Root", Email: " Root@Kasora.Test ", Password: "a-long-enough-password"}

	// Env kosong: tidak melakukan apa pun.
	repo := &fakeSuperadminRepo{}
	if created, err := EnsureSuperadmin(ctx, config.Superadmin{Name: "Root"}, repo, NewRules(newFakeConfig())); created || err != nil || repo.created != nil {
		t.Fatalf("empty env must be a no-op: %v %v", created, err)
	}

	created, err := EnsureSuperadmin(ctx, good, repo, NewRules(newFakeConfig()))
	if err != nil || !created {
		t.Fatalf("create: %v %v", created, err)
	}
	if repo.created.Email != "root@kasora.test" {
		t.Fatalf("email: %q", repo.created.Email)
	}
	if ok, _ := util.VerifyPassword(good.Password, repo.created.PasswordHash); !ok || strings.Contains(repo.created.PasswordHash, good.Password) {
		t.Fatal("password must be stored as an argon2id hash")
	}

	// Superadmin sudah ada: tidak membuat lagi.
	if created, err := EnsureSuperadmin(ctx, good, &fakeSuperadminRepo{exists: true}, NewRules(newFakeConfig())); created || err != nil {
		t.Fatalf("existing superadmin: %v %v", created, err)
	}

	for name, cfg := range map[string]config.Superadmin{
		"only email":    {Name: "Root", Email: "root@kasora.test"},
		"only password": {Name: "Root", Password: "a-long-enough-password"},
		"bad email":     {Name: "Root", Email: "root", Password: "a-long-enough-password"},
		"short pwd":     {Name: "Root", Email: "root@kasora.test", Password: "short"},
		"empty name":    {Name: " ", Email: "root@kasora.test", Password: "a-long-enough-password"},
	} {
		repo := &fakeSuperadminRepo{}
		if _, err := EnsureSuperadmin(ctx, cfg, repo, NewRules(newFakeConfig())); err == nil || repo.created != nil {
			t.Errorf("%s: want error and no write, got %v", name, err)
		}
	}
}

func ptr[T any](v T) *T { return &v }

func TestCreateMerchantUsesStatusMaster(t *testing.T) {
	u, repo := newMerchantUsecase(t)
	res, err := u.CreateMerchant(context.Background(), admin, validCreate())
	if err != nil || res.Merchant.Status != "TRIAL" {
		t.Fatalf("default must be the first selectable status: %v %+v", err, res.Merchant)
	}
	req := validCreate()
	req.Status = "active"
	if _, err := u.CreateMerchant(context.Background(), admin, req); err != nil || repo.created.Status != "ACTIVE" {
		t.Fatalf("lowercase input is normalized: %v", err)
	}
	for _, st := range []string{"GRACE", "SUSPENDED"} {
		req.Status = st
		if _, err := u.CreateMerchant(context.Background(), admin, req); !fieldsOf(err)["status"] {
			t.Errorf("%s is not selectable on create: %v", st, err)
		}
	}
}

func TestCreateMerchantSlugFollowsRulesTable(t *testing.T) {
	u, _ := newMerchantUsecase(t)
	cfg := newFakeConfig()
	cfg.rules = map[string]string{ruleSlugMinLength: "8", ruleSlugReserved: "krt-senopati"}
	u.rules = NewRules(cfg)
	for _, slug := range []string{"krt-senopati", "short"} {
		req := validCreate()
		req.Slug = slug
		if _, err := u.CreateMerchant(context.Background(), admin, req); !fieldsOf(err)["slug"] {
			t.Errorf("slug %q must be rejected by the table rules: %v", slug, err)
		}
	}
}

func TestListMerchantStatuses(t *testing.T) {
	u, _ := newMerchantUsecase(t)
	got, err := u.ListMerchantStatuses(context.Background(), admin)
	if err != nil || len(got.Items) != 4 || got.Items[0].StatusCode != "TRIAL" {
		t.Fatalf("%v %+v", err, got)
	}
	if _, err := u.ListMerchantStatuses(context.Background(), owner); !errors.Is(err, util.ErrForbidden) {
		t.Fatalf("only superadmin: %v", err)
	}
}
