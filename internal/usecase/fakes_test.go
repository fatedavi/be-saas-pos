package usecase

import (
	"context"
	"errors"

	"github.com/fatedavi/be-saas-pos/internal/entity"
)

// fakeConfigRepo meniru system_configs dan merchant_statuses. rules kosong = semua nilai bawaan.
type fakeConfigRepo struct {
	rules     map[string]string
	statuses  []entity.MerchantStatus
	rulesErr  error
	statusErr error
	ruleCalls int
}

func defaultStatusList() []entity.MerchantStatus {
	return []entity.MerchantStatus{
		{StatusCode: "TRIAL", Name: "Percobaan", AllowLogin: true, ShowPublic: true, SelectableOnCreate: true, SortOrder: 1},
		{StatusCode: "ACTIVE", Name: "Aktif", AllowLogin: true, ShowPublic: true, SelectableOnCreate: true, SortOrder: 2},
		{StatusCode: "GRACE", Name: "Grace Period", AllowLogin: true, ShowPublic: true, SortOrder: 3},
		{StatusCode: "SUSPENDED", Name: "Ditangguhkan", SortOrder: 4},
	}
}

func newFakeConfig() *fakeConfigRepo {
	return &fakeConfigRepo{rules: map[string]string{}, statuses: defaultStatusList()}
}

func (f *fakeConfigRepo) GetRuleValues(_ context.Context, keys []string) (map[string]string, error) {
	f.ruleCalls++
	if f.rulesErr != nil {
		return nil, f.rulesErr
	}
	out := map[string]string{}
	for _, k := range keys {
		if v, ok := f.rules[k]; ok {
			out[k] = v
		}
	}
	return out, nil
}

func (f *fakeConfigRepo) ListMerchantStatuses(context.Context) ([]entity.MerchantStatus, error) {
	if f.statusErr != nil {
		return nil, f.statusErr
	}
	return f.statuses, nil
}

var errBoom = errors.New("db down")

func defaultSlugRule() SlugRule { return parseRules(context.Background(), nil).Slug }

// fakeAuditRepo menyimpan entri yang ditulis dan menjawab List dari entri itu.
type fakeAuditRepo struct {
	entries   []entity.AuditEntry
	insertErr error
	listReq   entity.ListAuditLogsReq
	listItems []entity.AuditLog
	listTotal int
}

func (f *fakeAuditRepo) InsertAuditLog(_ context.Context, e entity.AuditEntry) error {
	if f.insertErr != nil {
		return f.insertErr
	}
	f.entries = append(f.entries, e)
	return nil
}

func (f *fakeAuditRepo) ListAuditLogs(_ context.Context, r entity.ListAuditLogsReq) ([]entity.AuditLog, int, error) {
	f.listReq = r
	return f.listItems, f.listTotal, nil
}

func (f *fakeAuditRepo) actions() []string {
	out := make([]string, len(f.entries))
	for i, e := range f.entries {
		out[i] = e.Action
	}
	return out
}
