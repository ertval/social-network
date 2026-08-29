/*
StackGate validates the Go compiler version, module configuration,
SQLite database parameters in .env AND the runtime SQLite wiring
(internal/platform/database/sqlite.go), the frontend scaffold
(Next.js/Bun), and the platform service directory structure (Gate #1).
*/

package gates

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Minimum Go release required in go.mod. The comparison is a proper
// ">= major.minor" semver check: a strings.HasPrefix test would wrongly
// reject 1.26 and wrongly accept 1.250.
const (
	minGoMajor = 1
	minGoMinor = 25
)

// requiredPlatformSubdirs must exist below internal/platform. All of them are
// present in the tree today, so this check is strict (no TODO pin needed).
var requiredPlatformSubdirs = []string{"database", "eventbus", "cache"}

// StackGate validates the entire development and runtime stack (Gate #1).
type StackGate struct {
	GoModPath   string // path to go.mod, defaults to "<RootDir>/go.mod"
	EnvPath     string // path to .env, defaults to "<RootDir>/.env"
	SqlitePath  string // path to runtime SQLite wiring, defaults to "<RootDir>/internal/platform/database/sqlite.go"
	FrontendDir string // path to frontend dir, defaults to "frontend-next" or "frontend"
	RootDir     string // root directory of the repository, defaults to GitRepoRoot()
}

func (g *StackGate) Name() string { return "stack" }

type pkgJSON struct {
	Dependencies    map[string]string `json:"dependencies"`
	DevDependencies map[string]string `json:"devDependencies"`
}

func (g *StackGate) Run() Result {
	rootDir := g.RootDir
	if rootDir == "" {
		rootDir = GitRepoRoot()
		if rootDir == "" {
			rootDir = "."
		}
	}

	goModPath := g.GoModPath
	if goModPath == "" {
		goModPath = filepath.Join(rootDir, "go.mod")
	}

	envPath := g.EnvPath
	if envPath == "" {
		envPath = filepath.Join(rootDir, ".env")
	}

	sqlitePath := g.SqlitePath
	if sqlitePath == "" {
		sqlitePath = filepath.Join(rootDir, "internal", "platform", "database", "sqlite.go")
	}

	what := "Go version, module path, SQLite WAL/busy_timeout configuration (.env and runtime sqlite.go wiring), frontend framework (Next.js/Bun), and platform service directory structure"
	why := "to ensure compile compatibility, correct database lock settings, and Next.js/Bun/platform readiness"

	var errors []string
	var skips []string
	var checkedDetails []string

	// 1. Go version and module check
	goVer, modPath, err := g.checkGoMod(goModPath)
	if err != nil {
		return Result{
			Gate:    g.Name(),
			Status:  "FAIL",
			Message: fmt.Sprintf("checked: %s | why: %s | status: FAIL - %v | debug: run 'cat %s'", what, why, err, goModPath),
		}
	}
	checkedDetails = append(checkedDetails, "Go "+goVer)
	if modPath != "social-network" {
		errors = append(errors, "expected module 'social-network' in go.mod, got '"+modPath+"'")
	}

	// 2. Database configuration in .env
	dbDetail, dbSkipped, err := g.checkDatabase(envPath)
	if err != nil {
		errors = append(errors, err.Error())
	} else if dbSkipped {
		skips = append(skips, dbDetail)
	} else {
		checkedDetails = append(checkedDetails, dbDetail)
	}

	// 3. Runtime SQLite wiring (AST check on internal/platform/database/sqlite.go)
	sqliteDetail, err := g.checkSqliteRuntime(sqlitePath)
	if err != nil {
		errors = append(errors, err.Error())
	} else {
		checkedDetails = append(checkedDetails, sqliteDetail)
	}

	// 4. Frontend validation (Next.js & Bun)
	feDetail, feSkipped, err := g.checkFrontend(rootDir)
	if err != nil {
		errors = append(errors, err.Error())
	} else if feSkipped {
		skips = append(skips, feDetail)
	} else {
		checkedDetails = append(checkedDetails, feDetail)
	}

	// 5. Platform Services
	platformDetail, err := g.checkPlatform(rootDir)
	if err != nil {
		errors = append(errors, err.Error())
	} else {
		checkedDetails = append(checkedDetails, platformDetail)
	}

	if len(errors) > 0 {
		message := fmt.Sprintf("checked: %s | why: %s | status: FAIL - %s", what, why, strings.Join(errors, "; "))
		if len(skips) > 0 {
			message += " | skipped: " + strings.Join(skips, "; ")
		}
		message += fmt.Sprintf(" | debug: run 'cat %s' or check '%s' settings", goModPath, envPath)
		return Result{
			Gate:    g.Name(),
			Status:  "FAIL",
			Message: message,
		}
	}

	if len(skips) > 0 {
		return Result{
			Gate:    g.Name(),
			Status:  "SKIP",
			Message: fmt.Sprintf("checked: %s | why: %s | status: SKIP - %s | verified: %s", what, why, strings.Join(skips, "; "), strings.Join(checkedDetails, ", ")),
		}
	}

	return Result{
		Gate:    g.Name(),
		Status:  "PASS",
		Message: fmt.Sprintf("checked: %s | why: %s | status: OK - %s", what, why, strings.Join(checkedDetails, ", ")),
	}
}

func (g *StackGate) checkGoMod(goModPath string) (string, string, error) {
	// #nosec G304
	goModFile, err := os.Open(goModPath)
	if err != nil {
		return "", "", fmt.Errorf("cannot open go.mod: %w", err)
	}
	defer goModFile.Close()

	var goVersion, modulePath string
	scanner := bufio.NewScanner(goModFile)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if val, ok := strings.CutPrefix(line, "go "); ok {
			goVersion = strings.TrimSpace(val)
		}
		if val, ok := strings.CutPrefix(line, "module "); ok {
			modulePath = strings.TrimSpace(val)
		}
	}

	if goVersion == "" {
		return "", modulePath, fmt.Errorf("missing go directive in go.mod (expected Go >= %d.%d)", minGoMajor, minGoMinor)
	}
	if !goVersionAtLeast(goVersion, minGoMajor, minGoMinor) {
		return goVersion, modulePath, fmt.Errorf("expected Go >= %d.%d in go.mod, got %q", minGoMajor, minGoMinor, goVersion)
	}
	return goVersion, modulePath, nil
}

// goVersionAtLeast reports whether a go.mod "go" directive (e.g. "1.25",
// "1.25.4", "1.26") denotes a Go release at or above major.minor. Patch
// versions and pre-release suffixes ("1.25rc1") are ignored for comparison.
func goVersionAtLeast(version string, major, minor int) bool {
	parts := strings.Split(strings.TrimPrefix(strings.TrimSpace(version), "v"), ".")
	if len(parts) < 2 {
		return false
	}
	gotMajor, err := strconv.Atoi(parts[0])
	if err != nil {
		return false
	}
	gotMinor, err := strconv.Atoi(leadingDigits(parts[1]))
	if err != nil {
		return false
	}
	if gotMajor != major {
		return gotMajor > major
	}
	return gotMinor >= minor
}

// leadingDigits returns the leading decimal-digit run of s ("" if none).
func leadingDigits(s string) string {
	i := 0
	for i < len(s) && s[i] >= '0' && s[i] <= '9' {
		i++
	}
	return s[:i]
}

// checkSqliteRuntime AST-verifies that the runtime SQLite wiring
// (internal/platform/database/sqlite.go) still enforces the single-connection
// guard and executes the WAL and busy_timeout pragmas. Without this check the
// gate only validated .env, so editing or deleting sqlite.go kept Gate #1
// green while the runtime silently lost the configured lock settings.

// notePragmaArg inspects a string argument of an Exec/ExecContext call and
// records whether it executes the WAL and busy_timeout pragmas.

// pragmaHasPositiveValue reports whether a PRAGMA assignment (e.g.
// "busy_timeout=5000") carries a positive numeric value.

// isIntLiteral reports whether expr is an integer basic literal equal to want
// (e.g. the "1" in SetMaxOpenConns(1)).

// parseEnvFile reads a .env file into a map. It skips blank lines and
// comments, strips an optional "export " prefix from keys and one pair of
// surrounding single or double quotes from values, and trims whitespace.

// unquoteEnvValue strips one pair of surrounding single or double quotes
// (e.g. DB_PRAGMA="..." or DB_PRAGMA='...').
