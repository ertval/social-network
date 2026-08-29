package gates

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSecurityGate_SQLConcat(t *testing.T) {
	dir := t.TempDir()
	code := `package repo

import "fmt"

func query(id string) string {
	return fmt.Sprintf("SELECT id FROM users WHERE id = %s", id)
}
`
	if err := os.WriteFile(filepath.Join(dir, "repo.go"), []byte(code), 0o600); err != nil {
		t.Fatal(err)
	}

	g := &SecurityGate{InternalDir: dir}
	errs, _ := g.runASTChecks()
	if len(errs) == 0 {
		t.Error("expected SQL injection warning, got none")
	}
}

func TestSecurityGate_SQLBinaryConcat(t *testing.T) {
	dir := t.TempDir()
	code := `package repo

type db struct{}

func (d *db) Exec(query string, args ...any) {}

func query(input string, d *db) {
	d.Exec("SELECT * FROM users WHERE name = '" + input + "'")
}
`
	if err := os.WriteFile(filepath.Join(dir, "repo.go"), []byte(code), 0o600); err != nil {
		t.Fatal(err)
	}

	g := &SecurityGate{InternalDir: dir}
	errs, _ := g.runASTChecks()
	if len(errs) == 0 {
		t.Error("expected SQL `+` concat violation, got none")
	}
	if len(errs) > 0 && !strings.Contains(errs[0], "string concatenation into Exec query") {
		t.Errorf("unexpected message: %v", errs)
	}
}

func TestSecurityGate_SQLConcatAllowlistedBuilder(t *testing.T) {
	dir := t.TempDir()
	code := `package repo

type db struct{}

func (d *db) QueryRow(query string, args ...any) {}

var whereClause = "name = ? AND id = ?"

func list(d *db) {
	d.QueryRow("SELECT id FROM users WHERE "+whereClause)
}
`
	if err := os.WriteFile(filepath.Join(dir, "repo.go"), []byte(code), 0o600); err != nil {
		t.Fatal(err)
	}

	g := &SecurityGate{InternalDir: dir}
	errs, warns := g.runASTChecks()
	if len(errs) != 0 {
		t.Errorf("allowlisted ?-placeholder builder must not fail, got: %v", errs)
	}
	if len(warns) == 0 || !strings.Contains(warns[0], "allowlisted") {
		t.Errorf("expected allowlist warning, got: %v", warns)
	}
}

func TestSecurityGate_OrderByWithoutSanitizer(t *testing.T) {
	dir := t.TempDir()
	code := `package repo

type db struct{}

func (d *db) QueryRow(query string, args ...any) {}

func list(sortCol string, d *db) {
	d.QueryRow("SELECT id FROM topics ORDER BY " + sortCol)
}
`
	if err := os.WriteFile(filepath.Join(dir, "repo.go"), []byte(code), 0o600); err != nil {
		t.Fatal(err)
	}

	g := &SecurityGate{InternalDir: dir}
	errs, _ := g.runASTChecks()
	found := false
	for _, e := range errs {
		if strings.Contains(e, "ORDER BY interpolation must use the sanitizeOrder") {
			found = true
		}
	}
	if !found {
		t.Errorf("expected ORDER BY whitelist violation, got: %v", errs)
	}
}

func TestSecurityGate_SQLConcatUnallowedCallExpr(t *testing.T) {
	dir := t.TempDir()
	code := `package repo

func get(db *sql.DB, param string) {
	db.Query("SELECT id FROM users WHERE " + fetchParam())
}
func fetchParam() string { return "id = 1" }
`
	if err := os.WriteFile(filepath.Join(dir, "repo.go"), []byte(code), 0o600); err != nil {
		t.Fatal(err)
	}

	g := &SecurityGate{InternalDir: dir}
	errs, _ := g.runASTChecks()
	if len(errs) == 0 {
		t.Error("expected SQL injection failure for unallowed fetchParam() call, got none")
	}
}
