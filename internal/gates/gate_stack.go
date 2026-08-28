/*
StackGate validates the Go compiler version, module configuration,
SQLite database parameters in .env AND the runtime SQLite wiring
(internal/platform/database/sqlite.go), the frontend scaffold
(Next.js/Bun), and the platform service directory structure (Gate #1).
*/

package gates

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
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

func (g *StackGate) checkDatabase(envPath string) (string, bool, error) {
	envVars, err := parseEnvFile(envPath)
	if err != nil {
		return "", false, fmt.Errorf("cannot open environment config: %w", err)
	}

	dbDriver := envVars["DB_DRIVER"]
	if dbDriver == "" {
		dbDriver = envVars["DATABASE_DRIVER"]
	}
	if dbDriver == "" {
		dbDriver = "sqlite3"
	}

	switch dbDriver {
	case "sqlite3", "sqlite":
		// DB_PRAGMA is the primary source; DSN variables are inspected too as
		// defense in depth, because the SQLite driver accepts pragmas through
		// the DSN as well. Case is normalized so wal/WAL both pass.
		pragmaSources := envVars["DB_PRAGMA"]
		for _, key := range []string{"DB_DSN", "DATABASE_DSN"} {
			if val := envVars[key]; val != "" {
				pragmaSources = strings.Join([]string{pragmaSources, val}, " ")
			}
		}
		normalized := strings.ToUpper(pragmaSources)

		if !strings.Contains(normalized, "_JOURNAL_MODE=WAL") {
			return "", false, errors.New("SQLite journal mode is not set to WAL (missing _journal_mode=WAL in DB_PRAGMA/DSN inside .env)")
		}
		if !strings.Contains(normalized, "_BUSY_TIMEOUT=5000") {
			return "", false, errors.New("SQLite busy timeout is not configured (missing _busy_timeout=5000 in DB_PRAGMA/DSN inside .env)")
		}
		return "SQLite (WAL & busy_timeout=5000)", false, nil
	case "postgres", "postgresql":
		// TODO(S6-SD-35): pinned SKIP. The SDS stack is SQLite, but DB_DRIVER is
		// an environment-specific config value, not a code defect, so a
		// non-sqlite driver SKIPs the WAL checks instead of FAILing (or
		// silently PASSing as "portable driver").
		return fmt.Sprintf("non-sqlite driver %s: WAL checks not applicable", dbDriver), true, nil
	default:
		return "", false, fmt.Errorf("unsupported DB_DRIVER: %s", dbDriver)
	}
}

// checkSqliteRuntime AST-verifies that the runtime SQLite wiring
// (internal/platform/database/sqlite.go) still enforces the single-connection
// guard and executes the WAL and busy_timeout pragmas. Without this check the
// gate only validated .env, so editing or deleting sqlite.go kept Gate #1
// green while the runtime silently lost the configured lock settings.
func (g *StackGate) checkSqliteRuntime(sqlitePath string) (string, error) {
	info, err := os.Stat(sqlitePath)
	if err != nil {
		return "", fmt.Errorf("runtime SQLite wiring missing: cannot stat %s (expected SetMaxOpenConns(1) plus Exec/ExecContext of PRAGMA journal_mode=WAL and PRAGMA busy_timeout)", sqlitePath)
	}
	if info.IsDir() {
		return "", fmt.Errorf("runtime SQLite wiring missing: %s is a directory, expected Go source", sqlitePath)
	}

	fset := token.NewFileSet()
	// #nosec G304
	file, parseErr := parser.ParseFile(fset, sqlitePath, nil, parser.AllErrors)
	if parseErr != nil || file == nil {
		return "", fmt.Errorf("cannot parse %s: %w", sqlitePath, parseErr)
	}

	var hasMaxOpenConns1, hasWAL, hasBusyTimeout bool
	ast.Inspect(file, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		switch sel.Sel.Name {
		case "SetMaxOpenConns":
			if len(call.Args) == 1 && isIntLiteral(call.Args[0], 1) {
				hasMaxOpenConns1 = true
			}
		case "ExecContext":
			// db.ExecContext(ctx, "PRAGMA ...")
			if len(call.Args) >= 2 {
				notePragmaArg(call.Args[1], &hasWAL, &hasBusyTimeout)
			}
		case "Exec":
			// db.Exec("PRAGMA ...")
			if len(call.Args) >= 1 {
				notePragmaArg(call.Args[0], &hasWAL, &hasBusyTimeout)
			}
		}
		return true
	})

	var missing []string
	if !hasMaxOpenConns1 {
		missing = append(missing, "SetMaxOpenConns(1) single-connection guard")
	}
	if !hasWAL {
		missing = append(missing, "Exec/ExecContext executing PRAGMA journal_mode=WAL")
	}
	if !hasBusyTimeout {
		missing = append(missing, "Exec/ExecContext executing PRAGMA busy_timeout=<ms>")
	}
	if len(missing) > 0 {
		return "", fmt.Errorf("runtime SQLite wiring incomplete in %s: missing %s", sqlitePath, strings.Join(missing, "; "))
	}

	return "SQLite runtime wiring verified (SetMaxOpenConns(1), PRAGMA journal_mode=WAL, PRAGMA busy_timeout)", nil
}

// notePragmaArg inspects a string argument of an Exec/ExecContext call and
// records whether it executes the WAL and busy_timeout pragmas.
func notePragmaArg(expr ast.Expr, hasWAL, hasBusyTimeout *bool) {
	lit, ok := expr.(*ast.BasicLit)
	if !ok || lit.Kind != token.STRING {
		return
	}
	value, err := strconv.Unquote(lit.Value)
	if err != nil {
		value = lit.Value
	}
	upper := strings.ToUpper(value)
	if strings.Contains(upper, "JOURNAL_MODE=WAL") {
		*hasWAL = true
	}
	if strings.Contains(upper, "BUSY_TIMEOUT=") && pragmaHasPositiveValue(upper, "BUSY_TIMEOUT=") {
		*hasBusyTimeout = true
	}
}

// pragmaHasPositiveValue reports whether a PRAGMA assignment (e.g.
// "busy_timeout=5000") carries a positive numeric value.
func pragmaHasPositiveValue(pragmaSQL, key string) bool {
	_, after, found := strings.Cut(pragmaSQL, key)
	if !found {
		return false
	}
	digits := leadingDigits(after)
	if digits == "" {
		return false
	}
	val, err := strconv.Atoi(digits)
	return err == nil && val > 0
}

// isIntLiteral reports whether expr is an integer basic literal equal to want
// (e.g. the "1" in SetMaxOpenConns(1)).
func isIntLiteral(expr ast.Expr, want int64) bool {
	lit, ok := expr.(*ast.BasicLit)
	if !ok || lit.Kind != token.INT {
		return false
	}
	val, err := strconv.ParseInt(strings.TrimSpace(lit.Value), 0, 64)
	return err == nil && val == want
}

func (g *StackGate) checkFrontend(rootDir string) (string, bool, error) {
	var frontendDir string
	if g.FrontendDir != "" {
		frontendDir = filepath.Join(rootDir, g.FrontendDir)
	} else {
		if _, err := os.Stat(filepath.Join(rootDir, "frontend-next")); err == nil {
			frontendDir = filepath.Join(rootDir, "frontend-next")
		} else {
			frontendDir = filepath.Join(rootDir, "frontend")
		}
	}

	pkgJSONPath := filepath.Join(frontendDir, "package.json")
	if _, err := os.Stat(pkgJSONPath); os.IsNotExist(err) {
		// An unscaffolded frontend is a SKIP, not a silent PASS: the gate must
		// not claim to have verified a stack that is not there.
		return "frontend is not scaffolded yet", true, nil
	}

	// #nosec G304
	pkgData, err := os.ReadFile(pkgJSONPath)
	if err != nil {
		return "", false, fmt.Errorf("cannot read frontend package.json: %w", err)
	}

	var pkg pkgJSON
	if err := json.Unmarshal(pkgData, &pkg); err != nil {
		return "", false, fmt.Errorf("cannot parse frontend package.json: %w", err)
	}

	var feErrors []string
	if !hasDependency(pkg, "next") {
		feErrors = append(feErrors, "Next.js dependency missing in frontend package.json")
	}

	// Check Bun lockfile: it must exist AND be non-empty (a 0-byte lockfile
	// would silently pass otherwise).
	nonEmptyLock, emptyLock := "", ""
	for _, name := range []string{"bun.lockb", "bun.lock"} {
		info, statErr := os.Stat(filepath.Join(frontendDir, name))
		if statErr != nil {
			continue
		}
		if info.Size() > 0 {
			nonEmptyLock = name
			break
		}
		if emptyLock == "" {
			emptyLock = name
		}
	}
	switch {
	case nonEmptyLock != "":
		// lockfile verified
	case emptyLock != "":
		feErrors = append(feErrors, fmt.Sprintf("Bun lockfile %s is empty (0 bytes)", emptyLock))
	default:
		feErrors = append(feErrors, "Bun lockfile (bun.lockb or bun.lock) not found in frontend directory")
	}

	if len(feErrors) > 0 {
		return "", false, fmt.Errorf("%s", strings.Join(feErrors, "; "))
	}

	return "Next.js/Bun verified", false, nil
}

func (g *StackGate) checkPlatform(rootDir string) (string, error) {
	platformDir := filepath.Join(rootDir, "internal", "platform")
	info, err := os.Stat(platformDir)
	if err != nil {
		if os.IsNotExist(err) {
			return "", errors.New("missing internal/platform directory")
		}
		return "", fmt.Errorf("cannot stat internal/platform: %w", err)
	}
	if !info.IsDir() {
		return "", errors.New("internal/platform is not a directory")
	}

	for _, sub := range requiredPlatformSubdirs {
		subInfo, statErr := os.Stat(filepath.Join(platformDir, sub))
		if statErr != nil {
			if os.IsNotExist(statErr) {
				return "", fmt.Errorf("missing internal/platform/%s directory", sub)
			}
			return "", fmt.Errorf("cannot stat internal/platform/%s: %w", sub, statErr)
		}
		if !subInfo.IsDir() {
			return "", fmt.Errorf("internal/platform/%s is not a directory", sub)
		}
	}

	return fmt.Sprintf("platform interface ready (%s)", strings.Join(requiredPlatformSubdirs, ", ")), nil
}

// parseEnvFile reads a .env file into a map. It skips blank lines and
// comments, strips an optional "export " prefix from keys and one pair of
// surrounding single or double quotes from values, and trims whitespace.
func parseEnvFile(path string) (map[string]string, error) {
	// #nosec G304
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	env := make(map[string]string)
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if val, ok := strings.CutPrefix(line, "export "); ok {
			line = strings.TrimSpace(val)
		}
		parts := strings.SplitN(line, "=", 2)
		if len(parts) != 2 {
			continue
		}
		key := strings.TrimSpace(parts[0])
		if key == "" {
			continue
		}
		env[key] = unquoteEnvValue(strings.TrimSpace(parts[1]))
	}
	return env, scanner.Err()
}

// unquoteEnvValue strips one pair of surrounding single or double quotes
// (e.g. DB_PRAGMA="..." or DB_PRAGMA='...').
func unquoteEnvValue(value string) string {
	if len(value) >= 2 {
		if (value[0] == '"' && value[len(value)-1] == '"') || (value[0] == '\'' && value[len(value)-1] == '\'') {
			return value[1 : len(value)-1]
		}
	}
	return value
}

func hasDependency(pkg pkgJSON, dep string) bool {
	if pkg.Dependencies != nil {
		if _, ok := pkg.Dependencies[dep]; ok {
			return true
		}
	}
	if pkg.DevDependencies != nil {
		if _, ok := pkg.DevDependencies[dep]; ok {
			return true
		}
	}
	return false
}
