package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/lib/pq"

	"github.com/fatedavi/be-saas-pos/internal/entity"
	"github.com/fatedavi/be-saas-pos/util"
)

const (
	pgUniqueViolation     = "23505"
	pgForeignKeyViolation = "23503"
	pgCheckViolation      = "23514"

	// Kunci advisory lock agar dua instance app yang start bersamaan tidak membuat dua superadmin.
	superadminBootstrapLock = 727001
)

type merchantRepository struct {
	db *sql.DB
}

func NewMerchantRepository(db *sql.DB) merchantRepository {
	return merchantRepository{db: db}
}

// queryer dipenuhi *sql.DB dan *sql.Tx.
type queryer interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

const platformMerchantSelect = `
	SELECT m.merchant_id, m.name, m.slug, m.queue_prefix, m.plan_id, p.name, m.status, ms.name,
	       m.current_period_start, m.current_period_end, m.template_id,
	       m.is_branch = 'Y', m.master_branch_id::text, m.is_active = 'Y',
	       (SELECT u.email FROM users u JOIN roles r ON r.role_id = u.role_id
	         WHERE u.merchant_id = m.merchant_id AND u.is_customer = 'N' AND r.name = 'owner'
	         ORDER BY u.created_at LIMIT 1),
	       m.created_at
	FROM merchants m
	JOIN plans p ON p.plan_id = m.plan_id
	JOIN merchant_statuses ms ON ms.status_code = m.status`

type rowScanner interface{ Scan(dest ...any) error }

func scanPlatformMerchant(row rowScanner) (entity.PlatformMerchant, error) {
	var m entity.PlatformMerchant
	var prefix, master, owner sql.NullString
	var start, end sql.NullTime
	var template sql.NullInt64
	if err := row.Scan(&m.MerchantID, &m.Name, &m.Slug, &prefix, &m.PlanID, &m.PlanName, &m.Status, &m.StatusName,
		&start, &end, &template, &m.IsBranch, &master, &m.IsActive, &owner, &m.CreatedAt); err != nil {
		return entity.PlatformMerchant{}, err
	}
	if prefix.Valid {
		m.QueuePrefix = &prefix.String
	}
	if master.Valid {
		m.MasterMerchantID = &master.String
	}
	if owner.Valid {
		m.OwnerEmail = &owner.String
	}
	if start.Valid {
		m.CurrentPeriodStart = &start.Time
	}
	if end.Valid {
		m.CurrentPeriodEnd = &end.Time
	}
	if template.Valid {
		t := int(template.Int64)
		m.TemplateID = &t
	}
	return m, nil
}

func getPlatformMerchant(ctx context.Context, q queryer, merchantID string) (entity.PlatformMerchant, error) {
	m, err := scanPlatformMerchant(q.QueryRowContext(ctx, platformMerchantSelect+` WHERE m.merchant_id = $1`, merchantID))
	if err != nil {
		return entity.PlatformMerchant{}, util.HandleError(err)
	}
	return m, nil
}

func (r merchantRepository) GetPlatformMerchant(ctx context.Context, merchantID string) (entity.PlatformMerchant, error) {
	return getPlatformMerchant(ctx, r.db, merchantID)
}

func (r merchantRepository) PlanExists(ctx context.Context, planID int) (bool, error) {
	var ok bool
	err := r.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM plans WHERE plan_id = $1 AND is_active = 'Y')`, planID).Scan(&ok)
	return ok, err
}

func (r merchantRepository) CreateMerchantWithOwner(ctx context.Context, n entity.NewMerchant) (entity.PlatformMerchant, entity.OwnerInfo, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return entity.PlatformMerchant{}, entity.OwnerInfo{}, err
	}
	defer func() { _ = tx.Rollback() }()

	var merchantID string
	err = tx.QueryRowContext(ctx, `
		INSERT INTO merchants (name, slug, queue_prefix, plan_id, status, current_period_start, current_period_end,
		                       template_id, is_branch, master_branch_id, `+auditInsertColumns+`)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, CASE WHEN $9::bool THEN 'Y' ELSE 'N' END, $10,
		        `+auditInsertValues("$11")+`)
		RETURNING merchant_id`,
		n.Name, n.Slug, n.QueuePrefix, n.PlanID, n.Status, n.CurrentPeriodStart, n.CurrentPeriodEnd,
		n.TemplateID, n.IsBranch, n.MasterMerchantID, actorArg(ctx)).Scan(&merchantID)
	if err != nil {
		return entity.PlatformMerchant{}, entity.OwnerInfo{}, mapPgError(err)
	}

	owner := entity.OwnerInfo{Name: n.OwnerName, Email: n.OwnerEmail, Phone: n.OwnerPhone}
	err = tx.QueryRowContext(ctx, `
		INSERT INTO users (name, merchant_id, email, phone, password_hash, role_id, must_change_password, `+auditInsertColumns+`)
		SELECT $1, $2, $3, NULLIF($4, ''), $5, r.role_id, 'Y', `+auditInsertValues("$6")+`
		FROM roles r WHERE r.name = 'owner' AND `+activeOnly("r")+`
		RETURNING user_id, role_id`,
		n.OwnerName, merchantID, n.OwnerEmail, n.OwnerPhone, n.OwnerPasswordHash, actorArg(ctx)).
		Scan(&owner.UserID, &owner.Role.RoleID)
	if errors.Is(err, sql.ErrNoRows) {
		return entity.PlatformMerchant{}, entity.OwnerInfo{}, errors.New("role 'owner' is missing: run the seed")
	}
	if err != nil {
		return entity.PlatformMerchant{}, entity.OwnerInfo{}, mapPgError(err)
	}
	owner.Role.Name = "owner"

	merchant, err := getPlatformMerchant(ctx, tx, merchantID)
	if err != nil {
		return entity.PlatformMerchant{}, entity.OwnerInfo{}, err
	}
	if err := tx.Commit(); err != nil {
		return entity.PlatformMerchant{}, entity.OwnerInfo{}, err
	}
	return merchant, owner, nil
}

func (r merchantRepository) ListPlatformMerchants(ctx context.Context, req entity.ListMerchantsReq) ([]entity.PlatformMerchant, int, error) {
	var where []string
	var args []any
	arg := func(v any) string {
		args = append(args, v)
		return fmt.Sprintf("$%d", len(args))
	}
	if req.Search != "" {
		p := "%" + likeEscaper.Replace(req.Search) + "%"
		ph := arg(p)
		where = append(where, fmt.Sprintf(`(m.name ILIKE %s ESCAPE '\' OR m.slug ILIKE %s ESCAPE '\')`, ph, ph))
	}
	if req.Status != "" {
		where = append(where, "m.status = "+arg(req.Status))
	}
	if req.PlanID != nil {
		where = append(where, "m.plan_id = "+arg(*req.PlanID))
	}
	switch {
	case req.IsActive != nil: // filter eksplisit menang
		where = append(where, "m.is_active = "+arg(flag(*req.IsActive)))
	case !req.IncludeInactive: // soft delete: bawaan hanya baris aktif
		where = append(where, activeOnly("m"))
	}
	clause := ""
	if len(where) > 0 {
		clause = " WHERE " + strings.Join(where, " AND ")
	}

	var total int
	if err := r.db.QueryRowContext(ctx, `SELECT count(*) FROM merchants m`+clause, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	// Nilai ORDER BY berasal dari whitelist (usecase), bukan dari input mentah.
	order := map[string]string{
		"name": "m.name ASC, m.merchant_id", "-name": "m.name DESC, m.merchant_id",
		"createdAt": "m.created_at ASC, m.merchant_id", "-createdAt": "m.created_at DESC, m.merchant_id",
	}[req.Sort]
	if order == "" {
		order = "m.created_at DESC, m.merchant_id"
	}
	query := platformMerchantSelect + clause + " ORDER BY " + order +
		" LIMIT " + arg(req.PerPage) + " OFFSET " + arg((req.Page-1)*req.PerPage)

	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, 0, err
	}
	defer func() { _ = rows.Close() }()

	items := []entity.PlatformMerchant{}
	for rows.Next() {
		m, err := scanPlatformMerchant(rows)
		if err != nil {
			return nil, 0, err
		}
		items = append(items, m)
	}
	return items, total, rows.Err()
}

func (r merchantRepository) UpdateMerchant(ctx context.Context, m entity.PlatformMerchant) (entity.PlatformMerchant, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return entity.PlatformMerchant{}, err
	}
	defer func() { _ = tx.Rollback() }()

	// #nosec G202 -- hanya menyambung konstanta helper audit (audit.go), tanpa input user
	res, err := tx.ExecContext(ctx, `
		UPDATE merchants SET name = $2, queue_prefix = $3, template_id = $4,
			current_period_start = $5, current_period_end = $6,
			is_active = CASE WHEN $7::bool THEN 'Y' ELSE 'N' END,
			`+auditSet("$8")+`
		WHERE merchant_id = $1`,
		m.MerchantID, m.Name, m.QueuePrefix, m.TemplateID, m.CurrentPeriodStart, m.CurrentPeriodEnd, m.IsActive, actorArg(ctx))
	if err != nil {
		return entity.PlatformMerchant{}, mapPgError(err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return entity.PlatformMerchant{}, util.ErrResourceNotFound
	}

	if !m.IsActive {
		// Merchant nonaktif: cabut semua refresh token user-nya agar tidak bisa memperpanjang sesi.
		if _, err := tx.ExecContext(ctx, `
			UPDATE sessions SET revoked_at = now()
			WHERE revoked_at IS NULL
			  AND user_id IN (SELECT user_id FROM users WHERE merchant_id = $1)`, m.MerchantID); err != nil {
			return entity.PlatformMerchant{}, err
		}
	}

	updated, err := getPlatformMerchant(ctx, tx, m.MerchantID)
	if err != nil {
		return entity.PlatformMerchant{}, err
	}
	if err := tx.Commit(); err != nil {
		return entity.PlatformMerchant{}, err
	}
	return updated, nil
}

func (r merchantRepository) CreateSuperadminIfNone(ctx context.Context, s entity.NewSuperadmin) (bool, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock($1)`, superadminBootstrapLock); err != nil {
		return false, err
	}
	var exists bool
	if err := tx.QueryRowContext(ctx, `
		SELECT EXISTS (SELECT 1 FROM users u JOIN roles r ON r.role_id = u.role_id
		               WHERE r.name = 'superadmin' AND u.is_customer = 'N')`).Scan(&exists); err != nil {
		return false, err
	}
	if exists {
		return false, nil
	}
	// #nosec G202 -- hanya menyambung konstanta helper audit (audit.go), tanpa input user
	res, err := tx.ExecContext(ctx, `
		INSERT INTO users (name, email, password_hash, role_id, `+auditInsertColumns+`)
		SELECT $1, $2, $3, role_id, `+auditInsertValues("$4")+` FROM roles WHERE name = 'superadmin' AND `+activeOnly("roles"),
		s.Name, s.Email, s.PasswordHash, actorArg(ctx))
	if err != nil {
		return false, mapPgError(err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return false, errors.New("role 'superadmin' is missing: run the seed")
	}
	return true, tx.Commit()
}

// likeEscaper mematikan karakter khusus LIKE agar input pencarian dianggap teks biasa.
var likeEscaper = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

// mapPgError menerjemahkan error constraint Postgres menjadi error domain.
func mapPgError(err error) error {
	var pqErr *pq.Error
	if !errors.As(err, &pqErr) {
		return err
	}
	switch pqErr.Code {
	case pgUniqueViolation:
		switch pqErr.Constraint {
		case "merchants_slug_key":
			return util.ErrSlugExists
		case "users_staff_email_key":
			return util.ErrEmailExists
		}
	case pgForeignKeyViolation:
		field := map[string]string{
			"merchants_plan_id_fkey":          "planId",
			"merchants_template_id_fkey":      "templateId",
			"merchants_master_branch_id_fkey": "masterMerchantId",
			"merchants_status_fkey":           "status",
		}[pqErr.Constraint]
		if field != "" {
			return &util.ValidationError{Errors: []util.FieldError{{Field: field, Message: "not found"}}}
		}
	case pgCheckViolation:
		return fmt.Errorf("%w: %s", util.ErrInvalidArgument, pqErr.Constraint)
	}
	return err
}

// GetTenantMerchant mengambil merchant milik tenant di context (merchant_id dari token).
func (r merchantRepository) GetTenantMerchant(ctx context.Context) (entity.TenantMerchant, error) {
	id, err := tenantID(ctx)
	if err != nil {
		return entity.TenantMerchant{}, err
	}
	var m entity.TenantMerchant
	var isBranch string
	err = r.db.QueryRowContext(ctx, `
		SELECT m.merchant_id, m.name, m.slug, m.status, ms.name, m.plan_id, p.name, m.is_branch
		FROM merchants m
		JOIN plans p ON p.plan_id = m.plan_id
		JOIN merchant_statuses ms ON ms.status_code = m.status
		WHERE m.merchant_id = $1`, id).
		Scan(&m.MerchantID, &m.Name, &m.Slug, &m.Status, &m.StatusName, &m.PlanID, &m.PlanName, &isBranch)
	if err != nil {
		return entity.TenantMerchant{}, util.HandleError(err)
	}
	m.IsBranch = isBranch == "Y"
	return m, nil
}
