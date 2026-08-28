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

func TestStackGate_Pass_WithValidFrontend(t *testing.T) {
	dir := createMockStack(t, compliantGoMod, compliantEnv, true, "frontend-next", compliantPkg, true)

	res := newStackGate(dir, "frontend-next").Run()
	if res.Status != "PASS" {
		t.Errorf("expected PASS, got %s: %s", res.Status, res.Message)
	}

	if !strings.Contains(res.Message, "status: OK") || !strings.Contains(res.Message, "Next.js/Bun verified") {
		t.Errorf("expected Next.js/Bun verified in output, got: %s", res.Message)
	}
}

// Old-behavior update: a missing frontend used to PASS as "not scaffolded
// yet"; it must now be a SKIP so the gate never claims verification it did
// not perform.
func TestStackGate_Skip_MissingFrontend(t *testing.T) {
	dir := createMockStack(t, compliantGoMod, compliantEnv, true, "", "", false)

	res := newStackGate(dir, "").Run()
	if res.Status != "SKIP" {
		t.Errorf("expected SKIP, got %s: %s", res.Status, res.Message)
	}
	if !strings.Contains(res.Message, "frontend is not scaffolded yet") {
		t.Errorf("expected 'frontend is not scaffolded yet' in message, got: %s", res.Message)
	}
	if strings.Contains(res.Message, "status: OK") {
		t.Errorf("missing frontend must not report OK, got: %s", res.Message)
	}
}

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

// The .env check also honors pragmas declared on the DSN variables.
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

// export prefix and surrounding quotes must be handled by the env parser.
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

// FAILs must still win over SKIPs: postgres + missing platform = FAIL.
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

func TestStackGate_Fail_MissingPlatform(t *testing.T) {
	dir := createMockStack(t, compliantGoMod, compliantEnv, false, "", "", false)

	res := newStackGate(dir, "").Run()
	if res.Status != "FAIL" {
		t.Errorf("expected FAIL, got %s: %s", res.Status, res.Message)
	}
	if !strings.Contains(res.Message, "missing internal/platform directory") {
		t.Errorf("expected platform dir error, got: %s", res.Message)
	}
}

func TestStackGate_Fail_PlatformFileNotDir(t *testing.T) {
	dir := createMockStack(t, compliantGoMod, compliantEnv, false, "", "", false)
	writeRepoFile(t, dir, filepath.Join("internal", "platform"), "this is a file, not a dir")

	res := newStackGate(dir, "").Run()
	if res.Status != "FAIL" {
		t.Errorf("expected FAIL, got %s: %s", res.Status, res.Message)
	}
	if !strings.Contains(res.Message, "internal/platform is not a directory") {
		t.Errorf("expected not-a-directory error, got: %s", res.Message)
	}
}

func TestStackGate_Fail_PlatformMissingSubdir(t *testing.T) {
	dir := createMockStack(t, compliantGoMod, compliantEnv, false, "", "", false)
	// Only the database subdir (with its sqlite.go fixture) is scaffolded.
	writeRepoFile(t, dir, filepath.Join("internal", "platform", "database", "sqlite.go"), sqliteFixture(1, true, true))

	res := newStackGate(dir, "").Run()
	if res.Status != "FAIL" {
		t.Errorf("expected FAIL, got %s: %s", res.Status, res.Message)
	}
	if !strings.Contains(res.Message, "missing internal/platform/eventbus directory") {
		t.Errorf("expected missing subdir error, got: %s", res.Message)
	}
}

func TestStackGate_Fail_InvalidFrontend(t *testing.T) {
	// Missing bun lockfile
	dir := createMockStack(t, compliantGoMod, compliantEnv, true, "frontend", compliantPkg, false)

	res := newStackGate(dir, "frontend").Run()
	if res.Status != "FAIL" {
		t.Errorf("expected FAIL, got %s: %s", res.Status, res.Message)
	}
	if !strings.Contains(res.Message, "Bun lockfile") {
		t.Errorf("expected missing lockfile error, got: %s", res.Message)
	}
}

// A 0-byte bun.lock must not pass as a present lockfile.
func TestStackGate_Fail_EmptyBunLock(t *testing.T) {
	dir := createMockStack(t, compliantGoMod, compliantEnv, true, "frontend-next", compliantPkg, false)
	writeRepoFile(t, dir, filepath.Join("frontend-next", "bun.lock"), "")

	res := newStackGate(dir, "frontend-next").Run()
	if res.Status != "FAIL" {
		t.Errorf("expected FAIL, got %s: %s", res.Status, res.Message)
	}
	if !strings.Contains(res.Message, "empty (0 bytes)") {
		t.Errorf("expected empty lockfile error, got: %s", res.Message)
	}
}

// An empty bun.lockb is tolerable when bun.lock is populated (and vice versa).
func TestStackGate_Pass_EmptyLockbWithValidLock(t *testing.T) {
	dir := createMockStack(t, compliantGoMod, compliantEnv, true, "frontend-next", compliantPkg, false)
	writeRepoFile(t, dir, filepath.Join("frontend-next", "bun.lockb"), "")
	writeRepoFile(t, dir, filepath.Join("frontend-next", "bun.lock"), nonEmptyBunLock)

	res := newStackGate(dir, "frontend-next").Run()
	if res.Status != "PASS" {
		t.Errorf("expected PASS, got %s: %s", res.Status, res.Message)
	}
}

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

// The live internal/platform/database/sqlite.go must satisfy the AST checks:
// copy the real file into a temp platform tree and run the gate over it.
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

func TestStackGate_HasDependency(t *testing.T) {
	pkg := pkgJSON{
		Dependencies:    map[string]string{"next": "^14.0.0"},
		DevDependencies: map[string]string{"typescript": "^5.0.0"},
	}

	if !hasDependency(pkg, "next") {
		t.Error("expected next in dependencies")
	}
	if !hasDependency(pkg, "typescript") {
		t.Error("expected typescript in devDependencies")
	}
	if hasDependency(pkg, "nonexistent") {
		t.Error("expected false for missing dep")
	}

	// Nil maps
	pkg2 := pkgJSON{}
	if hasDependency(pkg2, "anything") {
		t.Error("expected false for empty pkg")
	}

	// Nil Dependencies, non-nil DevDependencies
	pkg3 := pkgJSON{DevDependencies: map[string]string{"typescript": "^5.0.0"}}
	if !hasDependency(pkg3, "typescript") {
		t.Error("expected typescript in devDependencies")
	}
}
