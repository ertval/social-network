package gates

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestStackGate_Fail_MissingWAL(t *testing.T) {
	env := "DB_DRIVER=sqlite3\nDB_PRAGMA=_foreign_keys=on&_busy_timeout=5000\n"
	dir := createMockStack(t, compliantGoMod, env, true, "", "", false)

	res := newStackGate(dir, "").Run()
	if res.Status != "FAIL" {
		t.Errorf("expected FAIL, got %s: %s", res.Status, res.Message)
	}
	if !strings.Contains(res.Message, "SQLite journal mode is not set to WAL") {
		t.Errorf("expected WAL error, got: %s", res.Message)
	}
}

func TestStackGate_Fail_MissingBusyTimeout(t *testing.T) {
	env := "DB_DRIVER=sqlite3\nDB_PRAGMA=_foreign_keys=on&_journal_mode=WAL\n"
	dir := createMockStack(t, compliantGoMod, env, true, "", "", false)

	res := newStackGate(dir, "").Run()
	if res.Status != "FAIL" {
		t.Errorf("expected FAIL, got %s: %s", res.Status, res.Message)
	}
	if !strings.Contains(res.Message, "SQLite busy timeout is not configured") {
		t.Errorf("expected busy timeout error, got: %s", res.Message)
	}
}

func TestStackGate_Pass_DSNOnlyPragmas(t *testing.T) {
	cases := map[string]string{
		"DB_DSN":        "DB_DRIVER=sqlite3\nDB_DSN=file:db/data/forum.db?_journal_mode=WAL&_busy_timeout=5000\n",
		"DATABASE_DSN":  "DB_DRIVER=sqlite3\nDATABASE_DSN=file:db/data/forum.db?_journal_mode=WAL&_busy_timeout=5000\n",
		"case fallback": "DB_DRIVER=sqlite3\nDB_DSN=file:db/forum.db?_journal_mode=wal&_busy_timeout=5000\n",
	}

	for name, env := range cases {
		t.Run(name, func(t *testing.T) {
			dir := createMockStack(t, compliantGoMod, env, true, "frontend-next", compliantPkg, true)

			res := newStackGate(dir, "frontend-next").Run()
			if res.Status != "PASS" {
				t.Errorf("expected PASS, got %s: %s", res.Status, res.Message)
			}
			if !strings.Contains(res.Message, "SQLite (WAL & busy_timeout=5000)") {
				t.Errorf("expected SQLite detail in message, got: %s", res.Message)
			}
		})
	}
}

func TestStackGate_Pass_ExportQuotedPragmas(t *testing.T) {
	cases := map[string]string{
		"double quoted export":    "DB_DRIVER=sqlite3\nexport DB_PRAGMA=\"_foreign_keys=on&_journal_mode=WAL&_busy_timeout=5000\"\n",
		"single quoted lowercase": "DB_DRIVER=sqlite3\nexport DB_PRAGMA='_journal_mode=wal&_busy_timeout=5000'\n",
	}

	for name, env := range cases {
		t.Run(name, func(t *testing.T) {
			dir := createMockStack(t, compliantGoMod, env, true, "frontend-next", compliantPkg, true)

			res := newStackGate(dir, "frontend-next").Run()
			if res.Status != "PASS" {
				t.Errorf("expected PASS, got %s: %s", res.Status, res.Message)
			}
		})
	}
}

func TestStackGate_Skip_PostgresDriver(t *testing.T) {
	env := "DB_DRIVER=postgres\n"
	dir := createMockStack(t, compliantGoMod, env, true, "frontend-next", compliantPkg, true)

	res := newStackGate(dir, "frontend-next").Run()
	if res.Status != "SKIP" {
		t.Errorf("expected SKIP, got %s: %s", res.Status, res.Message)
	}
	if !strings.Contains(res.Message, "non-sqlite driver postgres: WAL checks not applicable") {
		t.Errorf("expected non-sqlite driver SKIP message, got: %s", res.Message)
	}
}

func TestStackGate_Fail_PostgresWithMissingPlatform(t *testing.T) {
	env := "DB_DRIVER=postgres\n"
	dir := createMockStack(t, compliantGoMod, env, false, "", "", false)

	res := newStackGate(dir, "").Run()
	if res.Status != "FAIL" {
		t.Errorf("expected FAIL due to missing platform, got: %s (%s)", res.Status, res.Message)
	}
	if !strings.Contains(res.Message, "missing internal/platform directory") {
		t.Errorf("expected platform error, got: %s", res.Message)
	}
}

func TestStackGate_Fail_UnsupportedDriver(t *testing.T) {
	env := "DB_DRIVER=mysql\n"
	dir := createMockStack(t, compliantGoMod, env, true, "", "", false)

	res := newStackGate(dir, "").Run()
	if res.Status != "FAIL" {
		t.Errorf("expected FAIL for unsupported driver, got: %s (%s)", res.Status, res.Message)
	}
	if !strings.Contains(res.Message, "unsupported DB_DRIVER") {
		t.Errorf("expected unsupported driver error, got: %s", res.Message)
	}
}

func TestStackGate_Fail_MissingSqliteRuntime(t *testing.T) {
	dir := createMockStack(t, compliantGoMod, compliantEnv, true, "", "", false)
	if err := os.Remove(filepath.Join(dir, "internal", "platform", "database", "sqlite.go")); err != nil {
		t.Fatal(err)
	}

	res := newStackGate(dir, "").Run()
	if res.Status != "FAIL" {
		t.Errorf("expected FAIL, got %s: %s", res.Status, res.Message)
	}
	if !strings.Contains(res.Message, "runtime SQLite wiring missing") {
		t.Errorf("expected runtime SQLite wiring error, got: %s", res.Message)
	}
}

func TestStackGate_Fail_SqliteMissingMaxOpenConns(t *testing.T) {
	dir := createMockStack(t, compliantGoMod, compliantEnv, true, "", "", false)
	writeRepoFile(t, dir, filepath.Join("internal", "platform", "database", "sqlite.go"), sqliteFixture(0, true, true))

	res := newStackGate(dir, "").Run()
	if res.Status != "FAIL" {
		t.Errorf("expected FAIL, got %s: %s", res.Status, res.Message)
	}
	if !strings.Contains(res.Message, "SetMaxOpenConns(1)") {
		t.Errorf("expected SetMaxOpenConns(1) error, got: %s", res.Message)
	}
}

func TestStackGate_Fail_SqliteMaxOpenConnsNotOne(t *testing.T) {
	dir := createMockStack(t, compliantGoMod, compliantEnv, true, "", "", false)
	writeRepoFile(t, dir, filepath.Join("internal", "platform", "database", "sqlite.go"), sqliteFixture(10, true, true))

	res := newStackGate(dir, "").Run()
	if res.Status != "FAIL" {
		t.Errorf("expected FAIL, got %s: %s", res.Status, res.Message)
	}
	if !strings.Contains(res.Message, "SetMaxOpenConns(1)") {
		t.Errorf("expected SetMaxOpenConns(1) error, got: %s", res.Message)
	}
}

func TestStackGate_Fail_SqliteMissingWALPragma(t *testing.T) {
	dir := createMockStack(t, compliantGoMod, compliantEnv, true, "", "", false)
	writeRepoFile(t, dir, filepath.Join("internal", "platform", "database", "sqlite.go"), sqliteFixture(1, false, true))

	res := newStackGate(dir, "").Run()
	if res.Status != "FAIL" {
		t.Errorf("expected FAIL, got %s: %s", res.Status, res.Message)
	}
	if !strings.Contains(res.Message, "PRAGMA journal_mode=WAL") {
		t.Errorf("expected WAL pragma error, got: %s", res.Message)
	}
}

func TestStackGate_Fail_SqliteMissingBusyTimeoutPragma(t *testing.T) {
	dir := createMockStack(t, compliantGoMod, compliantEnv, true, "", "", false)
	writeRepoFile(t, dir, filepath.Join("internal", "platform", "database", "sqlite.go"), sqliteFixture(1, true, false))

	res := newStackGate(dir, "").Run()
	if res.Status != "FAIL" {
		t.Errorf("expected FAIL, got %s: %s", res.Status, res.Message)
	}
	if !strings.Contains(res.Message, "PRAGMA busy_timeout") {
		t.Errorf("expected busy_timeout pragma error, got: %s", res.Message)
	}
}

func TestStackGate_Pass_LiveSqliteWiringFixture(t *testing.T) {
	repoSqlite := filepath.Join("..", "..", "internal", "platform", "database", "sqlite.go")
	data, err := os.ReadFile(repoSqlite) // #nosec G304 -- test fixture path relative to package dir
	if err != nil {
		t.Skipf("live sqlite.go not reachable from test dir: %v", err)
	}

	dir := createMockStack(t, compliantGoMod, compliantEnv, true, "frontend-next", compliantPkg, true)
	// Overwrite the fixture wiring with the live file's content.
	writeRepoFile(t, dir, filepath.Join("internal", "platform", "database", "sqlite.go"), string(data))

	res := newStackGate(dir, "").Run()
	if res.Status != "PASS" {
		t.Errorf("expected PASS for live sqlite.go wiring, got %s: %s", res.Status, res.Message)
	}
	if !strings.Contains(res.Message, "SQLite runtime wiring verified") {
		t.Errorf("expected runtime wiring detail, got: %s", res.Message)
	}
}
