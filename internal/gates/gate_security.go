/*
SecurityGate runs static analysis security checks (Gate #8).
It executes 'gosec ./...' and 'govulncheck ./...' when available (third-party
vulnerabilities only — stdlib findings are informational by design; see
hasThirdPartyVulns. TODO(S6-SD-35): evaluate failing on stdlib vulns via
govulncheck -json), and performs custom AST-based verification of:
  - bcrypt hashing cost (must be >= 12, incl. aliased bcrypt imports)
  - SQL string concatenation into Exec/Query calls (with an allowlist for
    validated ?-placeholder builders)
  - ORDER BY interpolation guarded by a sanitizeOrder* whitelist
  - WebSocket CheckOrigin rules (recursive body scan, nil Upgrader check)
  - WebSocket timeouts (writeWait/pongWait/pingPeriod/maxMessageSize)
  - upload MIME detection via http.DetectContentType
  - session cookie flags (HttpOnly, SameSite, no literal Secure:false)
*/

package gates

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
)

// SecurityGate checks security patterns (Gate #8).
// Primary: gosec. Custom AST checks always run (bcrypt cost, SQL concat).
type SecurityGate struct {
	InternalDir string // defaults to "internal"
}

func (g *SecurityGate) Name() string { return "security" }

func (g *SecurityGate) Run() Result {
	what := "source code for security vulnerabilities, bcrypt hashing cost, SQL query construction, WebSocket origin rules and timeouts, upload MIME detection, and session cookie flags"
	why := "to identify OWASP Top 10 risks (like SQL injection or CSRF) and enforce secure coding policies (bcrypt cost >= 12)"

	var errors []string
	var debugCmds []string

	gosecOK := toolAvailable("gosec")
	vulnOK := toolAvailable("govulncheck")

	// Run gosec if available
	if gosecOK {
		var gosecDirs []string
		for _, dir := range NewDirs {
			gosecDirs = append(gosecDirs, "./"+dir+"/...")
		}
		args := append([]string{"-quiet"}, gosecDirs...)
		// #nosec G204
		cmd := ExecCommand("gosec", args...)
		if _, err := cmd.CombinedOutput(); err != nil {
			errors = append(errors, "gosec found potential vulnerabilities")
			debugCmds = append(debugCmds, "gosec ./...")
		}
	}

	// Run govulncheck if available
	if vulnOK {
		args := append([]string{}, NewPkgs...)
		// #nosec G204
		cmd := ExecCommand("govulncheck", args...)
		out, err := cmd.CombinedOutput()
		if err != nil {
			if hasThirdPartyVulns(string(out)) {
				errors = append(errors, "govulncheck detected vulnerable third-party dependencies")
				debugCmds = append(debugCmds, "govulncheck ./...")
			}
		}
	}

	// Always run custom AST checks (gosec doesn't cover bcrypt cost)
	astErrors, warnings := g.runASTChecks()
	errors = append(errors, astErrors...)
	errors = append(errors, g.checkWSConstants()...)
	errors = append(errors, g.checkCookieFlags()...)
	errors = append(errors, g.checkDetectContentType()...)
	if len(astErrors) > 0 || len(warnings) > 0 {
		debugCmds = append(debugCmds, "review code for SQL concatenation, weak bcrypt costs, WebSocket origin bypasses, unwhitelisted ORDER BY interpolation, or drifted WebSocket timeouts")
	}

	if len(errors) > 0 {
		debugStr := "run security checkers manually"
		if len(debugCmds) > 0 {
			debugStr = strings.Join(debugCmds, " OR ")
		}
		msg := fmt.Sprintf("checked: %s | why: %s | status: FAIL - %s | debug: %s", what, why, strings.Join(errors, "; "), debugStr)
		if len(warnings) > 0 {
			msg += " | warnings: " + strings.Join(warnings, "; ")
		}
		return Result{
			Gate:    g.Name(),
			Status:  "FAIL",
			Message: msg,
		}
	}

	warnStr := ""
	if len(warnings) > 0 {
		warnStr = " | warnings: " + strings.Join(warnings, "; ")
	}

	// Both external tools missing -> SKIP (fail-visible), never a silent PASS.
	var missing []string
	if !gosecOK {
		missing = append(missing, "gosec")
	}
	if !vulnOK {
		missing = append(missing, "govulncheck")
	}
	if len(missing) == 2 {
		return Result{
			Gate:    g.Name(),
			Status:  "SKIP",
			Message: fmt.Sprintf("checked: %s | why: %s | status: SKIP - security tools not found: %s (AST checks passed)%s | debug: install the Go dev tools and add $(go env GOPATH)/bin to PATH", what, why, strings.Join(missing, ", "), warnStr),
		}
	}

	suffix := "gosec + govulncheck + AST"
	if !gosecOK {
		suffix = "govulncheck + AST"
	} else if !vulnOK {
		suffix = "gosec + AST"
	}
	return Result{
		Gate:    g.Name(),
		Status:  "PASS",
		Message: fmt.Sprintf("checked: %s | why: %s | status: OK - no security issues found (verified via %s)%s", what, why, suffix, warnStr),
	}
}

func (g *SecurityGate) runASTChecks() (errs []string, warns []string) {
	fset := token.NewFileSet()

	if g.InternalDir != "" {
		return g.runTestASTChecks(fset, &errs, &warns)
	}

	return g.runProdASTChecks(fset, &errs, &warns)
}

func (g *SecurityGate) inspectFile(fset *token.FileSet, path string, errors *[]string, warnings *[]string) {
	f, parseErr := parser.ParseFile(fset, path, nil, parser.AllErrors)
	if parseErr != nil || f == nil {
		*errors = append(*errors, fmt.Sprintf("%s: unparseable source file: %v", path, parseErr))
		return
	}
	// Path relative to the internal root: used for the CheckOrigin empty-origin
	// allowlist (internal/core/server/ws.go) and violation messages.
	rel := path
	if g.InternalDir != "" {
		rel = strings.TrimPrefix(strings.TrimPrefix(path, g.InternalDir), "/")
	}
	ast.Inspect(f, func(n ast.Node) bool {
		switch node := n.(type) {
		case *ast.CallExpr:
			errs, warns := checkSQLConcat(fset, node, rel)
			*errors = append(*errors, errs...)
			*warnings = append(*warnings, warns...)
			*errors = append(*errors, checkBcryptCost(fset, f, node, rel)...)
		case *ast.KeyValueExpr, *ast.AssignStmt, *ast.FuncDecl:
			// Skip the gate's own source: its AST helpers legitimately contain
			// `return true` statements and CheckOrigin-like names.
			if strings.Contains(path, "internal/gates/") {
				return true
			}
			errs, warns := checkCheckOrigin(fset, node, rel)
			*errors = append(*errors, errs...)
			*warnings = append(*warnings, warns...)
		}
		return true
	})
}

func (g *SecurityGate) runTestASTChecks(fset *token.FileSet, errors, warnings *[]string) ([]string, []string) {
	err := filepath.Walk(g.InternalDir, func(walkPath string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() {
			return nil
		}
		if !strings.HasSuffix(walkPath, ".go") || strings.HasSuffix(walkPath, "_test.go") {
			return nil
		}
		g.inspectFile(fset, walkPath, errors, warnings)
		return nil
	})
	if err != nil && !os.IsNotExist(err) {
		*errors = append(*errors, fmt.Sprintf("cannot read %s: %v", g.InternalDir, err))
	}
	return *errors, *warnings
}

func (g *SecurityGate) runProdASTChecks(fset *token.FileSet, errors, warnings *[]string) ([]string, []string) {
	for _, dir := range NewDirs {
		info, err := os.Stat(dir)
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			*errors = append(*errors, fmt.Sprintf("cannot stat %s: %v", dir, err))
			continue
		}

		if !info.IsDir() {
			if strings.HasSuffix(dir, ".go") && !strings.HasSuffix(dir, "_test.go") {
				g.inspectFile(fset, dir, errors, warnings)
			}
			continue
		}

		err = filepath.Walk(dir, func(walkPath string, info os.FileInfo, err error) error {
			if err != nil {
				return err
			}
			if info.IsDir() {
				return nil
			}
			if !strings.HasSuffix(walkPath, ".go") || strings.HasSuffix(walkPath, "_test.go") {
				return nil
			}
			g.inspectFile(fset, walkPath, errors, warnings)
			return nil
		})
		if err != nil {
			*errors = append(*errors, fmt.Sprintf("cannot walk %s: %v", dir, err))
		}
	}
	return *errors, *warnings
}

func hasThirdPartyVulns(output string) bool {
	blocks := strings.Split(output, "Vulnerability #")
	if len(blocks) <= 1 {
		return false
	}
	for _, block := range blocks[1:] {
		if !strings.Contains(block, "Standard library") {
			return true
		}
	}
	return false
}

// internalRoot returns the root directory AST checks operate on.
func (g *SecurityGate) internalRoot() string {
	if g.InternalDir != "" {
		return g.InternalDir
	}
	return "internal"
}
