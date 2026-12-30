package db

import (
	"context"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/fatedavi/be-saas-pos/util"
)

// Tabel tanpa kolom audit default: sessions (data sesi) dan audit_logs (tabel audit itu sendiri).
var noAuditTables = map[string]bool{"sessions": true, "audit_logs": true}

var (
	insertRe = regexp.MustCompile(`(?is)INSERT\s+INTO\s+([a-z_]+)`)
	updateRe = regexp.MustCompile(`(?is)\bUPDATE\s+([a-z_]+)\s+SET`)
)

// TestWritesUseAuditHelpers menjaga aturan PSPDI-3: setiap INSERT/UPDATE pada tabel ber-audit
// memakai helper baku (auditInsertColumns / auditSet) alih-alih menulis created_by/updated_by
// sendiri. Pengecualian yang disengaja ditandai komentar `-- audit:system` di SQL.
func TestWritesUseAuditHelpers(t *testing.T) {
	fset := token.NewFileSet()
	pkgs, err := parser.ParseDir(fset, ".", func(fi fs.FileInfo) bool { return !strings.HasSuffix(fi.Name(), "_test.go") }, 0)
	if err != nil {
		t.Fatal(err)
	}
	checked := 0
	for _, pkg := range pkgs {
		for _, file := range pkg.Files {
			for _, decl := range file.Decls {
				fn, ok := decl.(*ast.FuncDecl)
				if !ok || fn.Body == nil {
					continue
				}
				var sql strings.Builder
				idents := map[string]bool{}
				ast.Inspect(fn.Body, func(n ast.Node) bool {
					switch v := n.(type) {
					case *ast.BasicLit:
						if v.Kind == token.STRING {
							if s, err := strconv.Unquote(v.Value); err == nil {
								sql.WriteString(s + "\n")
							}
						}
					case *ast.Ident:
						idents[v.Name] = true
					}
					return true
				})
				text := sql.String()
				for _, m := range insertRe.FindAllStringSubmatch(text, -1) {
					checked++
					if noAuditTables[m[1]] || strings.Contains(text, "audit:system") {
						continue
					}
					if !idents["auditInsertColumns"] {
						t.Errorf("%s: INSERT INTO %s must use auditInsertColumns/auditInsertValues", fn.Name.Name, m[1])
					}
				}
				for _, m := range updateRe.FindAllStringSubmatch(text, -1) {
					checked++
					if noAuditTables[m[1]] || strings.Contains(text, "audit:system") {
						continue
					}
					if !idents["auditSet"] {
						t.Errorf("%s: UPDATE %s must use auditSet", fn.Name.Name, m[1])
					}
				}
			}
		}
	}
	if checked < 5 {
		t.Fatalf("scanner looks broken: only %d statements found", checked)
	}
}

func TestHelpers(t *testing.T) {
	if actorArg(context.Background()) != nil {
		t.Fatal("no actor must become NULL")
	}
	if got := actorArg(util.WithActor(context.Background(), "u-1")); got != "u-1" {
		t.Fatalf("got %v", got)
	}
	if got := auditSet("$3"); got != "updated_at = now(), updated_by = $3::uuid" {
		t.Fatal(got)
	}
	if got := auditInsertValues("$6"); got != "$6::uuid, $6::uuid" {
		t.Fatal(got)
	}
	if activeOnly("m") != "m.is_active = 'Y'" || flag(true) != "Y" || flag(false) != "N" {
		t.Fatal("soft-delete helpers")
	}
}
