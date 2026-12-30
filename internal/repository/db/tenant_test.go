package db

import (
	"context"
	"errors"
	"testing"

	"github.com/fatedavi/be-saas-pos/util"
)

func TestTenantIDFailsClosed(t *testing.T) {
	if _, err := tenantID(context.Background()); !errors.Is(err, util.ErrForbidden) {
		t.Fatalf("no tenant must be refused, got %v", err)
	}
	id, err := tenantID(util.WithTenant(context.Background(), "m-1"))
	if err != nil || id != "m-1" {
		t.Fatalf("%q %v", id, err)
	}
}
