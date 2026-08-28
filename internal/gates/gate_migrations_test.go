package gates

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeMigrationFile(t *testing.T, dir, name string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte("SELECT 1;"), 0o600); err != nil {
		t.Fatal(err)
	}
}

func writeMigrationPair(t *testing.T, dir, base string) {
	t.Helper()
	writeMigrationFile(t, dir, base+".up.sql")
	writeMigrationFile(t, dir, base+".down.sql")
}

func TestMigrationsGate_NoDirSkip(t *testing.T) {
	g := &MigrationsGate{MigrationDir: "/nonexistent"}
	result := g.Run()
	if result.Status != "SKIP" {
		t.Errorf("expected SKIP for missing dir, got %s: %s", result.Status, result.Message)
	}
	if !strings.Contains(result.Message, "no migration directory exists") {
		t.Errorf("expected clear skip message for missing dir, got: %s", result.Message)
	}
}

func TestMigrationsGate_EmptyDirSkip(t *testing.T) {
	dir := t.TempDir() // exists but contains no migration files at all
	g := &MigrationsGate{MigrationDir: dir}
	result := g.Run()
	if result.Status != "SKIP" {
		t.Errorf("expected SKIP for empty migration dir, got %s: %s", result.Status, result.Message)
	}
}

func TestMigrationsGate_MissingDown(t *testing.T) {
	dir := t.TempDir()
	writeMigrationFile(t, dir, "000001_init.up.sql")

	g := &MigrationsGate{MigrationDir: dir}
	result := g.Run()
	if result.Status != "FAIL" {
		t.Errorf("expected FAIL for missing down migration, got %s: %s", result.Status, result.Message)
	}
	if !strings.Contains(result.Message, "missing down migration") {
		t.Errorf("expected missing down migration error, got: %s", result.Message)
	}
}

func TestMigrationsGate_BadFilename(t *testing.T) {
	dir := t.TempDir()
	// Both halves present but neither follows the NNNNNN_name convention.
	writeMigrationFile(t, dir, "init.up.sql")
	writeMigrationFile(t, dir, "init.down.sql")

	g := &MigrationsGate{MigrationDir: dir}
	result := g.Run()
	if result.Status != "FAIL" {
		t.Errorf("expected FAIL for badly formatted migration filename, got %s: %s", result.Status, result.Message)
	}
	if !strings.Contains(result.Message, "invalid up migration filename") {
		t.Errorf("expected invalid up migration filename error, got: %s", result.Message)
	}
}

func TestMigrationsGate_GapInSequence(t *testing.T) {
	dir := t.TempDir()
	writeMigrationPair(t, dir, "000001_init")
	writeMigrationPair(t, dir, "000003_follows") // 000002 missing

	g := &MigrationsGate{MigrationDir: dir}
	result := g.Run()
	if result.Status != "FAIL" {
		t.Errorf("expected FAIL for gap in migration sequence, got %s: %s", result.Status, result.Message)
	}
	if !strings.Contains(result.Message, "gap in up migration sequence") {
		t.Errorf("expected gap error, got: %s", result.Message)
	}
}

func TestMigrationsGate_DuplicateNumber(t *testing.T) {
	dir := t.TempDir()
	writeMigrationPair(t, dir, "000001_init")
	writeMigrationPair(t, dir, "000002_first")
	writeMigrationPair(t, dir, "000002_second") // duplicate number 000002

	g := &MigrationsGate{MigrationDir: dir}
	result := g.Run()
	if result.Status != "FAIL" {
		t.Errorf("expected FAIL for duplicate migration number, got %s: %s", result.Status, result.Message)
	}
	if !strings.Contains(result.Message, "duplicate migration number") {
		t.Errorf("expected duplicate migration number error, got: %s", result.Message)
	}
}

func TestMigrationsGate_OrphanDown(t *testing.T) {
	dir := t.TempDir()
	writeMigrationFile(t, dir, "000001_init.down.sql") // no matching up script

	g := &MigrationsGate{MigrationDir: dir}
	result := g.Run()
	if result.Status != "FAIL" {
		t.Errorf("expected FAIL for orphan down migration, got %s: %s", result.Status, result.Message)
	}
	if !strings.Contains(result.Message, "orphan down migration") {
		t.Errorf("expected orphan down migration error, got: %s", result.Message)
	}
}

func TestMigrationsGate_CompliantSet(t *testing.T) {
	dir := t.TempDir()
	writeMigrationPair(t, dir, "000001_initial_schema")
	writeMigrationPair(t, dir, "000002_user_profile_fields")
	writeMigrationPair(t, dir, "000003_topic_privacy")

	g := &MigrationsGate{MigrationDir: dir}
	result := g.Run()
	if result.Status != "PASS" {
		t.Errorf("expected PASS for compliant migration set, got %s: %s", result.Status, result.Message)
	}
}

func TestMigrationsGate_ReadDirError(t *testing.T) {
	// Pass a file path instead of a directory to force os.ReadDir failure
	dir := t.TempDir()
	filePath := filepath.Join(dir, "migrations.txt")
	if err := os.WriteFile(filePath, []byte(""), 0o600); err != nil {
		t.Fatal(err)
	}
	g := &MigrationsGate{MigrationDir: filePath}
	res := g.Run()
	if res.Status != "FAIL" {
		t.Errorf("expected FAIL for file path as migration dir, got: %s (%s)", res.Status, res.Message)
	}
}
