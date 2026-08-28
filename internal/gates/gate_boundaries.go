/*
BoundariesGate validates D5 import boundary rules between packages.
It uses 'golangci-lint run --enable-only=depguard' to check boundaries,
with an AST-based parser fallback if golangci-lint is not installed.

Both paths exclude *_test.go files by design (S6-SD-35 G-04): depguard skips
them via `run.tests: false` in .golangci.yml (it was `tests: true`, which let
test files violate boundaries the AST fallback still skipped, so the two
paths could disagree on the same tree), and the AST fallback skips them
explicitly.

The AST fallback walks every feature slice directory recursively and applies
the D5 matrix by the file's location inside the slice (deny-by-default for
root and support sub-packages such as helpers/): store may not import
transport/commands/queries, transport may not import store, commands/queries
may not import store/transport, each own-slice or cross-slice. Unparseable
files never fail the gate; they are collected and surfaced as `| warnings:
...` annotations in the result message.
*/

package gates

import (
	"fmt"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
)

// BoundariesGate validates D5 import boundary rules (Gate #3).
// Primary: golangci-lint with depguard. Fallback: recursive AST scan of every
// feature slice directory.
type BoundariesGate struct {
	InternalDir string // defaults to "internal"
}

func (g *BoundariesGate) Name() string { return "d5-boundaries" }

func (g *BoundariesGate) Run() Result {
	what := "import boundaries between vertical slices and layers"
	why := "to prevent modularity leaks and ensure domain logic remains decoupled from transport and store implementations"

	// Try golangci-lint first (depguard rules in .golangci.yml)
	if toolAvailable("golangci-lint") {
		cmd := ExecCommand("golangci-lint", "run", "--enable-only=depguard", "--timeout=5m")
		out, err := cmd.CombinedOutput()
		if err != nil {
			// Non-zero exit = violations found
			return Result{
				Gate:    g.Name(),
				Status:  "FAIL",
				Message: fmt.Sprintf("checked: %s | why: %s | status: FAIL - depguard violations:\n%s | debug: run 'golangci-lint run --enable-only=depguard'", what, why, string(out)),
			}
		}
		return Result{
			Gate:    g.Name(),
			Status:  "PASS",
			Message: fmt.Sprintf("checked: %s | why: %s | status: OK - no forbidden imports found (verified via golangci-lint depguard)", what, why),
		}
	}

	// Fallback: AST-based check
	return g.runAST(what, why)
}

func (g *BoundariesGate) runAST(what, why string) Result {
	dir := g.InternalDir
	if dir == "" {
		dir = "internal"
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		return Result{
			Gate:    g.Name(),
			Status:  "SKIP",
			Message: fmt.Sprintf("checked: %s | why: %s | status: SKIP - cannot read %s: %v", what, why, dir, err),
		}
	}

	// Get working directory for path trimming
	wd, _ := os.Getwd()

	var violations, warnings []string

	// Walk EVERY directory of every feature slice recursively: coverage is
	// deny-by-default, so support sub-packages (e.g. helpers/) cannot bypass
	// the gate the way they did when only transport/store/commands/queries
	// were scanned (S6-SD-35 G-04).
	for _, e := range entries {
		if !e.IsDir() || !isFeatureSlice(dir, e.Name()) {
			continue
		}
		v, w := scanFeatureDir(filepath.Join(dir, e.Name()), wd)
		violations = append(violations, v...)
		warnings = append(warnings, w...)
	}

	if len(violations) > 0 {
		msg := fmt.Sprintf("checked: %s | why: %s | status: FAIL - %s | debug: review AST boundary import violations",
			what, why, strings.Join(violations, "; "))
		if len(warnings) > 0 {
			msg += " | warnings: " + strings.Join(warnings, "; ")
		}
		return Result{
			Gate:    g.Name(),
			Status:  "FAIL",
			Message: msg,
		}
	}

	msg := fmt.Sprintf("checked: %s | why: %s | status: OK - no forbidden imports found (verified via AST fallback)", what, why)
	if len(warnings) > 0 {
		msg += " | warnings: " + strings.Join(warnings, "; ")
	}
	return Result{
		Gate:    g.Name(),
		Status:  "PASS",
		Message: msg,
	}
}

// forbiddenFragments maps a Go file's location inside a feature slice (slash
// separated path relative to the slice directory) to the import fragments it
// must never contain, per the D5 matrix:
//
//	store     -> may not import any slice's transport, commands or queries
//	transport -> may not import any slice's store
//	commands  -> may not import any slice's store or transport
//	queries   -> may not import any slice's store or transport
//	anything else (slice root files, helpers/, ...): deny-by-default, same
//	as commands/queries (no store/transport imports)
//
// Fragments match own-slice AND cross-slice imports: a commands file
// importing social-network/internal/follow/store is flagged exactly like one
// importing social-network/internal/user/store.
func forbiddenFragments(relToFeature string) []string {
	scope := relToFeature
	if i := strings.IndexByte(scope, '/'); i >= 0 {
		scope = scope[:i]
	}
	switch scope {
	case "store":
		return []string{"/transport", "/commands", "/queries"}
	case "transport":
		return []string{"/store"}
	case "commands", "queries":
		return []string{"/store", "/transport"}
	default:
		// Deny-by-default: slice root and support sub-packages.
		return []string{"/store", "/transport"}
	}
}

// scanFeatureDir walks the entire feature directory recursively and checks
// every non-test Go file's imports against the D5 matrix (forbiddenFragments).
// It returns the boundary violations found plus warnings for files that could
// not be parsed: unparseable files are surfaced as annotations instead of
// silently skipped, but they never fail the gate on their own.
func scanFeatureDir(featureDir, wd string) (violations, warnings []string) {
	fset := token.NewFileSet()

	err := filepath.Walk(featureDir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() {
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}

		f, parseErr := parser.ParseFile(fset, path, nil, parser.ImportsOnly)
		if parseErr != nil {
			// Unparseable files are reported as warnings, not failures.
			warnings = append(warnings, fmt.Sprintf("unparseable file skipped: %s (%v)", trimPathPrefix(path, wd), parseErr))
			return nil
		}

		rel, relErr := filepath.Rel(featureDir, path)
		if relErr != nil {
			rel = path
		}
		forbidden := forbiddenFragments(filepath.ToSlash(rel))

		for _, imp := range f.Imports {
			importPath := strings.Trim(imp.Path.Value, `"`)
			if !strings.Contains(importPath, "internal/") {
				continue
			}
			for _, frag := range forbidden {
				if strings.HasSuffix(importPath, frag) || strings.Contains(importPath, frag+"/") {
					pos := fset.Position(imp.Pos())
					violations = append(violations, fmt.Sprintf("D5: %s:%d imports %s", trimPathPrefix(pos.Filename, wd), pos.Line, importPath))
				}
			}
		}
		return nil
	})
	if err != nil {
		violations = append(violations, fmt.Sprintf("walk error in %s: %v", featureDir, err))
	}

	return violations, warnings
}

// trimPathPrefix makes a scanned file path relative to the working directory
// so gate messages reference repo-relative paths.
func trimPathPrefix(path, wd string) string {
	if wd != "" {
		return strings.TrimPrefix(path, wd+"/")
	}
	return path
}
