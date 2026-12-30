package db

import (
	"context"

	"github.com/fatedavi/be-saas-pos/util"
)

// Kolom audit (created_at, created_by, updated_at, updated_by, is_active) ada di semua tabel
// kecuali audit_logs dan sessions. Aturan bakunya, supaya tidak ada kode yang mengisinya manual:
//
//   - created_at, updated_at, is_active: default kolom di database.
//   - created_by, updated_by: dari user pelaku di context (util.WithActor) lewat actorArg;
//     NULL untuk aksi sistem.
//
// Pola SQL:
//
//	INSERT INTO t (..., "+auditInsertColumns+") VALUES (..., "+auditInsertValues("$n")+")
//	UPDATE t SET ..., "+auditSet("$n")+" WHERE ...
//
// audit_test.go memastikan setiap INSERT/UPDATE tabel ber-audit memakai pola ini.
const (
	auditInsertColumns = "created_by, updated_by"
	activeFlag         = "Y"
	inactiveFlag       = "N"
)

// actorArg adalah argumen untuk placeholder uuid; nil menjadi NULL.
func actorArg(ctx context.Context) any {
	if id := util.ActorFrom(ctx); id != "" {
		return id
	}
	return nil
}

// auditInsertValues mengisi created_by dan updated_by dengan placeholder yang sama.
func auditInsertValues(ph string) string { return ph + "::uuid, " + ph + "::uuid" }

// auditSet mengisi kolom audit untuk UPDATE.
func auditSet(ph string) string { return "updated_at = now(), updated_by = " + ph + "::uuid" }

// activeOnly adalah filter soft delete baku: baris nonaktif tidak muncul kecuali diminta.
func activeOnly(alias string) string { return alias + ".is_active = '" + activeFlag + "'" }

func flag(active bool) string {
	if active {
		return activeFlag
	}
	return inactiveFlag
}
