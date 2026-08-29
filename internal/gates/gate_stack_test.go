package gates

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// Compliant fixture contents used as the base for every mock stack. Negative
// tests mutate exactly one dimension of these.
const (
	compliantGoMod = "module social-network\ngo 1.25\n"
	compliantEnv   = "DB_DRIVER=sqlite3\nDB_PRAGMA=_foreign_keys=on&_journal_mode=WAL&_busy_timeout=5000\n"
	compliantPkg   = `{"dependencies": {"next": "^14.0.0"}}`
	// nonEmptyBunLock models a real (text) bun.lock; only non-emptiness matters.
	nonEmptyBunLock = "{\n  \"lockfileVersion\": 1,\n  \"workspaces\": {}\n}\n"
)

// sqliteFixture builds a parseable sqlite.go fixture modeled on the live
// internal/platform/database/sqlite.go wiring. maxOpenConns <= 0 omits the
// SetMaxOpenConns call; wal/busy toggle the corresponding pragma execs.
func sqliteFixture(maxOpenConns int, wal, busy bool) string {
	var b strings.Builder
	b.WriteString("package database\n\nimport (\n\t\"context\"\n\t\"database/sql\"\n)\n\n")
	b.WriteString("func newSQLite(dsn string) (*sql.DB, error) {\n")
	b.WriteString("\tdb, err := sql.Open(\"sqlite3\", dsn)\n\tif err != nil {\n\t\treturn nil, err\n\t}\n")
	if maxOpenConns > 0 {
		b.WriteString("\tdb.SetMaxOpenConns(")
		b.WriteString(strconv.Itoa(maxOpenConns))
		b.WriteString(")\n")
	}
	if wal {
		b.WriteString("\tif _, err := db.ExecContext(context.Background(), \"PRAGMA journal_mode=WAL\"); err != nil {\n\t\treturn nil, err\n\t}\n")
	}
	if busy {
		b.WriteString("\tif _, err := db.ExecContext(context.Background(), \"PRAGMA busy_timeout=5000\"); err != nil {\n\t\treturn nil, err\n\t}\n")
	}
	b.WriteString("\treturn db, nil\n}\n")
	return b.String()
}

// writeRepoFile writes content to rel (relative to dir), creating parents.
func writeRepoFile(t *testing.T, dir, rel, content string) {
	t.Helper()
	path := filepath.Join(dir, rel)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	// #nosec G703 - rel paths come from in-test fixtures, not user input
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

// writeMockPlatform creates internal/platform with the required subdirs
// (database, eventbus, cache) and, unless sqliteContent is empty, a
// sqlite.go wiring fixture.
func writeMockPlatform(t *testing.T, dir, sqliteContent string) {
	t.Helper()
	for _, sub := range requiredPlatformSubdirs {
		if err := os.MkdirAll(filepath.Join(dir, "internal", "platform", sub), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if sqliteContent != "" {
		writeRepoFile(t, dir, filepath.Join("internal", "platform", "database", "sqlite.go"), sqliteContent)
	}
}

// createMockStack scaffolds a temp repo: go.mod, .env, a compliant platform
// tree (with sqlite.go fixture), and optionally a frontend dir with
// package.json and a non-empty bun.lock file.
func createMockStack(t *testing.T, goModContent, envContent string, createPlatform bool, frontendSubdir string, pkgJSONContent string, createBunLock bool) string {
	t.Helper()
	dir := t.TempDir()

	if goModContent != "" {
		writeRepoFile(t, dir, "go.mod", goModContent)
	}

	if envContent != "" {
		writeRepoFile(t, dir, ".env", envContent)
	}

	if createPlatform {
		writeMockPlatform(t, dir, sqliteFixture(1, true, true))
	}

	if frontendSubdir == "" {
		return dir
	}

	fePath := filepath.Join(dir, frontendSubdir)
	if err := os.MkdirAll(fePath, 0o700); err != nil {
		t.Fatal(err)
	}
	if pkgJSONContent != "" {
		writeRepoFile(t, dir, filepath.Join(frontendSubdir, "package.json"), pkgJSONContent)
	}
	if createBunLock {
		writeRepoFile(t, dir, filepath.Join(frontendSubdir, "bun.lock"), nonEmptyBunLock)
	}

	return dir
}

// newStackGate wires a StackGate against a mock dir. frontendDir may be ""
// (default resolution: frontend-next, then frontend).
func newStackGate(dir, frontendDir string) *StackGate {
	return &StackGate{
		GoModPath:   filepath.Join(dir, "go.mod"),
		EnvPath:     filepath.Join(dir, ".env"),
		FrontendDir: frontendDir,
		RootDir:     dir,
	}
}

func TestStackGate_GoVersionMatrix(t *testing.T) {
	cases := []struct {
		name       string
		goMod      string
		wantStatus string
		wantMsg    string
	}{
		{"go 1.25 passes", "module social-network\ngo 1.25\n", "PASS", ""},
		{"go 1.25.4 passes", "module social-network\ngo 1.25.4\n", "PASS", ""},
		{"go 1.26 passes", "module social-network\ngo 1.26\n", "PASS", ""},
		{"go 1.24 fails", "module social-network\ngo 1.24\n", "FAIL", "expected Go >= 1.25 in go.mod"},
		{"missing go directive fails", "module social-network\n", "FAIL", "missing go directive in go.mod"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := createMockStack(t, tc.goMod, compliantEnv, true, "frontend-next", compliantPkg, true)
			res := newStackGate(dir, "frontend-next").Run()

			if res.Status != tc.wantStatus {
				t.Errorf("expected %s, got %s: %s", tc.wantStatus, res.Status, res.Message)
			}
			if tc.wantMsg != "" && !strings.Contains(res.Message, tc.wantMsg) {
				t.Errorf("expected message to contain %q, got: %s", tc.wantMsg, res.Message)
			}
		})
	}
}

// TestGoVersionAtLeast pins the semver comparison itself (a plain HasPrefix
// would reject 1.26 and accept 1.250).
func TestGoVersionAtLeast(t *testing.T) {
	cases := []struct {
		version string
		want    bool
	}{
		{"1.25", true},
		{"1.25.4", true},
		{"1.26", true},
		{"1.25rc1", true}, // pre-release suffix of the same minor
		{"1.250", true},   // 1.250 > 1.25 numerically
		{"1.24", false},
		{"1.24.9", false},
		{"1", false},
		{"", false},
		{"abc", false},
	}
	for _, tc := range cases {
		if got := goVersionAtLeast(tc.version, 1, 25); got != tc.want {
			t.Errorf("goVersionAtLeast(%q, 1, 25) = %v, want %v", tc.version, got, tc.want)
		}
	}
}

// Old-behavior update: a missing frontend used to PASS as "not scaffolded
// yet"; it must now be a SKIP so the gate never claims verification it did
// not perform.

func TestStackGate_Fail_WrongGoVersion(t *testing.T) {
	goMod := "module social-network\ngo 1.22\n"
	dir := createMockStack(t, goMod, compliantEnv, true, "", "", false)

	res := newStackGate(dir, "").Run()
	if res.Status != "FAIL" {
		t.Errorf("expected FAIL, got %s: %s", res.Status, res.Message)
	}
	if !strings.Contains(res.Message, "expected Go >= 1.25 in go.mod") {
		t.Errorf("expected Go >= 1.25 error in message, got: %s", res.Message)
	}
}

// The .env check also honors pragmas declared on the DSN variables.

// export prefix and surrounding quotes must be handled by the env parser.

func TestParseEnvFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), ".env")
	content := "# comment line\n" +
		"\n" +
		"export A=1\n" +
		"B=\"two words\"\n" +
		"C='three = parts'\n" +
		"D=plain\n" +
		"export E=\"quoted export\"\n" +
		"  F = spaced  \n" +
		"noequals\n"
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}

	env, err := parseEnvFile(path)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	want := map[string]string{
		"A": "1",
		"B": "two words",
		"C": "three = parts",
		"D": "plain",
		"E": "quoted export",
		"F": "spaced",
	}
	for key, expect := range want {
		if got := env[key]; got != expect {
			t.Errorf("env[%q] = %q, want %q", key, got, expect)
		}
	}
	if len(env) != len(want) {
		t.Errorf("expected %d keys, got %d: %v", len(want), len(env), env)
	}
}

// Old-behavior update: DB_DRIVER=postgres used to PASS as "portable driver";
// per SDS the stack is SQLite, so non-sqlite drivers must SKIP with an
// explicit message instead (pinned via TODO(S6-SD-35) in gate_stack.go).

// FAILs must still win over SKIPs: postgres + missing platform = FAIL.

// A 0-byte bun.lock must not pass as a present lockfile.

// An empty bun.lockb is tolerable when bun.lock is populated (and vice versa).

func TestStackGate_MissingGoMod(t *testing.T) {
	dir := t.TempDir()

	res := newStackGate(dir, "").Run()
	if res.Status != "FAIL" {
		t.Errorf("expected FAIL for missing go.mod, got: %s (%s)", res.Status, res.Message)
	}
	if !strings.Contains(res.Message, "cannot open go.mod") {
		t.Errorf("expected go.mod open error, got: %s", res.Message)
	}
}

// --- Runtime SQLite wiring (AST checks on sqlite.go) ---

// The live internal/platform/database/sqlite.go must satisfy the AST checks:
// copy the real file into a temp platform tree and run the gate over it.
