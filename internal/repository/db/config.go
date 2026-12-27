package db

import (
	"context"
	"database/sql"

	"github.com/lib/pq"

	"github.com/fatedavi/be-saas-pos/internal/entity"
)

// configRepository membaca data referensi: aturan (system_configs) dan master status merchant.
type configRepository struct {
	db *sql.DB
}

func NewConfigRepository(db *sql.DB) configRepository {
	return configRepository{db: db}
}

// GetRuleValues mengembalikan nilai untuk key yang diminta (hanya baris aktif).
// Key yang tidak ada di tabel tidak muncul di hasil.
func (r configRepository) GetRuleValues(ctx context.Context, keys []string) (map[string]string, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT config_key, config_value FROM system_configs
		WHERE config_key = ANY($1) AND is_active = 'Y'`, pq.Array(keys))
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	values := map[string]string{}
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return nil, err
		}
		values[k] = v
	}
	return values, rows.Err()
}

func (r configRepository) ListMerchantStatuses(ctx context.Context) ([]entity.MerchantStatus, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT status_code, name, COALESCE(description, ''), allow_login = 'Y', show_public = 'Y',
		       selectable_on_create = 'Y', sort_order
		FROM merchant_statuses WHERE is_active = 'Y'
		ORDER BY sort_order, status_code`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	list := []entity.MerchantStatus{}
	for rows.Next() {
		var s entity.MerchantStatus
		if err := rows.Scan(&s.StatusCode, &s.Name, &s.Description, &s.AllowLogin, &s.ShowPublic, &s.SelectableOnCreate, &s.SortOrder); err != nil {
			return nil, err
		}
		list = append(list, s)
	}
	return list, rows.Err()
}
