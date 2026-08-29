package gates

import (
	"bufio"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"strconv"
	"strings"
)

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

func isIntLiteral(expr ast.Expr, want int64) bool {
	lit, ok := expr.(*ast.BasicLit)
	if !ok || lit.Kind != token.INT {
		return false
	}
	val, err := strconv.ParseInt(strings.TrimSpace(lit.Value), 0, 64)
	return err == nil && val == want
}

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

func unquoteEnvValue(value string) string {
	if len(value) >= 2 {
		if (value[0] == '"' && value[len(value)-1] == '"') || (value[0] == '\'' && value[len(value)-1] == '\'') {
			return value[1 : len(value)-1]
		}
	}
	return value
}
