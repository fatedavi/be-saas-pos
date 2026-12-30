package util

import (
	"context"
	"testing"
)

func TestTenantContext(t *testing.T) {
	if TenantFrom(context.Background()) != "" {
		t.Fatal("no tenant by default")
	}
	if TenantFrom(WithTenant(context.Background(), "m-1")) != "m-1" {
		t.Fatal("tenant must round-trip")
	}
}
