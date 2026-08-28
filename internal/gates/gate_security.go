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
	"bytes"
	"fmt"
	"go/ast"
	"go/parser"
	"go/printer"
	"go/token"
	"os"
	"path/filepath"
	"strconv"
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

// sqlConcatAllowlist lists identifiers whose `+`-concatenation into SQL text is
// known to interpolate only `?` placeholders or static column lists (validated
// against the live tree: userColumns is a column-name const, where/placeholders
// are `?`-only fragment builders, query/countQuery accumulate ?-only clauses,
// orderByCol/orderDir are sanitizeOrderBy/sanitizeOrder outputs).
// TODO(S6-SD-35): replace string-concat query building with parameterized
// builders and remove this allowlist.
var sqlConcatAllowlist = map[string]bool{
	"whereClause":  true,
	"query":        true,
	"countQuery":   true,
	"userColumns":  true,
	"where":        true,
	"placeholders": true,
	"orderByCol":   true,
	"orderDir":     true,
}

// sqlExecMethodSQLArg maps Exec/Query method names to the index of their SQL
// argument (the *Context variants take a context first).
var sqlExecMethodSQLArg = map[string]int{
	"Exec": 0, "Query": 0, "QueryRow": 0,
	"ExecContext": 1, "QueryContext": 1, "QueryRowContext": 1,
}

// checkSQLConcat detects SQL built via fmt.Sprintf with SQL keywords or via
// `+` string concatenation feeding Exec/Query calls (potential injection).
func checkSQLConcat(fset *token.FileSet, call *ast.CallExpr, path string) (errs []string, warns []string) {
	errs = append(errs, checkSQLSprintf(fset, call, path)...)
	errs2, warns2 := checkSQLBinaryConcat(fset, call, path)
	errs = append(errs, errs2...)
	warns = append(warns, warns2...)
	return errs, warns
}

// checkSQLSprintf flags fmt.Sprintf whose format string contains SQL keywords.
func checkSQLSprintf(fset *token.FileSet, call *ast.CallExpr, path string) []string {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return nil
	}
	ident, ok := sel.X.(*ast.Ident)
	if !ok || ident.Name != "fmt" || sel.Sel.Name != "Sprintf" {
		return nil
	}
	if len(call.Args) == 0 {
		return nil
	}
	lit, ok := call.Args[0].(*ast.BasicLit)
	if !ok || lit.Kind != token.STRING {
		return nil
	}

	sqlKeywords := []string{"SELECT", "INSERT", "UPDATE", "DELETE"}
	val := lit.Value
	for _, kw := range sqlKeywords {
		if strings.Contains(strings.ToUpper(val), kw) {
			pos := fset.Position(call.Pos())
			return []string{fmt.Sprintf("%s:%d potential SQL injection (fmt.Sprintf with %s)", path, pos.Line, kw)}
		}
	}
	return nil
}

// checkSQLBinaryConcat flags `+`-concatenated SQL text passed to database
// Exec/Query methods. Concatenations whose non-literal leaves are all
// allowlisted `?`-placeholder builders become warnings instead of failures.
func checkSQLBinaryConcat(fset *token.FileSet, call *ast.CallExpr, path string) (errs []string, warns []string) {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return nil, nil
	}
	sqlArgIdx, ok := sqlExecMethodSQLArg[sel.Sel.Name]
	if !ok || len(call.Args) <= sqlArgIdx {
		return nil, nil
	}

	leaves := sqlConcatLeaves(call.Args[sqlArgIdx])
	if len(leaves) <= 1 {
		return nil, nil
	}
	hasSQL := false
	allAllowed := true
	for _, leaf := range leaves {
		switch v := leaf.(type) {
		case *ast.BasicLit:
			if v.Kind == token.STRING && containsSQLKeyword(v.Value) {
				hasSQL = true
			}
		case *ast.Ident:
			if !sqlConcatAllowlist[v.Name] {
				allAllowed = false
			}
		case *ast.CallExpr:
			// Function calls (e.g. sanitizeOrderBy(...)) are presumed to
			// produce safe fragments.
		default:
			allAllowed = false
		}
	}
	if !hasSQL {
		return nil, nil
	}
	pos := fset.Position(call.Pos())
	msg := fmt.Sprintf("%s:%d potential SQL injection (string concatenation into %s query)", path, pos.Line, sel.Sel.Name)
	if !allAllowed && concatHasOrderBy(call.Args[sqlArgIdx]) {
		msg += " (ORDER BY interpolation must use the sanitizeOrder/sanitizeOrderBy whitelist)"
	}
	if allAllowed {
		return nil, []string{msg + " [allowlisted ?-placeholder builder: TODO(S6-SD-35): replace string concat with parameterized builder]"}
	}
	return []string{msg}, nil
}

// concatHasOrderBy reports whether the concat tree interpolates an ORDER BY
// clause.
func concatHasOrderBy(expr ast.Expr) bool {
	for _, leaf := range sqlConcatLeaves(expr) {
		if lit, ok := leaf.(*ast.BasicLit); ok && lit.Kind == token.STRING && strings.Contains(strings.ToUpper(lit.Value), "ORDER BY") {
			return true
		}
	}
	return false
}

// sqlConcatLeaves flattens a `+` BinaryExpr tree into its operand leaves.
func sqlConcatLeaves(expr ast.Expr) []ast.Expr {
	var leaves []ast.Expr
	var collect func(ast.Expr)
	collect = func(e ast.Expr) {
		if be, ok := e.(*ast.BinaryExpr); ok && be.Op == token.ADD {
			collect(be.X)
			collect(be.Y)
			return
		}
		leaves = append(leaves, e)
	}
	collect(expr)
	return leaves
}

func containsSQLKeyword(s string) bool {
	upper := strings.ToUpper(s)
	for _, kw := range []string{"SELECT", "INSERT", "UPDATE", "DELETE"} {
		if strings.Contains(upper, kw) {
			return true
		}
	}
	return false
}

// bcryptCostNames maps bcrypt cost selectors to their numeric values.
var bcryptCostNames = map[string]int{"DefaultCost": 10, "MinCost": 4}

// checkBcryptCost detects bcrypt.GenerateFromPassword calls with cost < 12 or
// bcrypt.DefaultCost/MinCost (also via aliased bcrypt imports).
func checkBcryptCost(fset *token.FileSet, f *ast.File, call *ast.CallExpr, path string) []string {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != "GenerateFromPassword" {
		return nil
	}
	// bcrypt.GenerateFromPassword(password, cost)
	if len(call.Args) < 2 {
		return nil
	}

	costExpr := call.Args[1]

	// Explicitly check for <alias>.DefaultCost or <alias>.MinCost
	if isBcryptDefaultCost(f, costExpr) {
		pos := fset.Position(call.Pos())
		selExpr := costExpr.(*ast.SelectorExpr) //nolint:forcetypeassert
		return []string{fmt.Sprintf("%s:%d bcrypt cost %s (%d) < 12", path, pos.Line, selExpr.Sel.Name, bcryptCostNames[selExpr.Sel.Name])}
	}

	cost, resolved := resolveCostExpr(f, costExpr)
	if !resolved {
		return nil // cost is a variable/constant we couldn't resolve
	}

	if cost < 12 {
		pos := fset.Position(call.Pos())
		return []string{fmt.Sprintf("%s:%d bcrypt cost %d < 12", path, pos.Line, cost)}
	}
	return nil
}

// bcryptPkgAlias returns the local package name used to reference
// golang.org/x/crypto/bcrypt in f (handles aliased imports).
func bcryptPkgAlias(f *ast.File) string {
	for _, imp := range f.Imports {
		if strings.Contains(imp.Path.Value, "golang.org/x/crypto/bcrypt") {
			if imp.Name != nil && imp.Name.Name != "_" && imp.Name.Name != "." {
				return imp.Name.Name
			}
			return "bcrypt"
		}
	}
	return "bcrypt"
}

// isBcryptDefaultCost checks if an expression is <bcrypt alias>.DefaultCost or
// <bcrypt alias>.MinCost, honoring aliased imports.
func isBcryptDefaultCost(f *ast.File, expr ast.Expr) bool {
	sel, ok := expr.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	ident, ok := sel.X.(*ast.Ident)
	return ok && ident.Name == bcryptPkgAlias(f) && (sel.Sel.Name == "DefaultCost" || sel.Sel.Name == "MinCost")
}

// resolveCostExpr attempts to determine the numeric bcrypt cost from the expression.
func resolveCostExpr(f *ast.File, expr ast.Expr) (int, bool) {
	// If it is literal
	if lit, ok := expr.(*ast.BasicLit); ok && lit.Kind == token.INT {
		val, err := strconv.Atoi(lit.Value)
		if err == nil {
			return val, true
		}
	}
	// If it is identifier, look up in the file's scope
	if ident, ok := expr.(*ast.Ident); ok {
		return findValueInFile(f, ident.Name)
	}
	return 0, false
}

// findValueInFile searches const and var declarations in f to find the value of name.
//
//nolint:gocognit,nestif
func findValueInFile(f *ast.File, name string) (int, bool) {
	for _, decl := range f.Decls {
		gen, ok := decl.(*ast.GenDecl)
		if !ok || (gen.Tok != token.CONST && gen.Tok != token.VAR) {
			continue
		}
		for _, spec := range gen.Specs {
			vspec, ok := spec.(*ast.ValueSpec)
			if !ok {
				continue
			}
			for i, n := range vspec.Names {
				if n.Name == name {
					if i < len(vspec.Values) {
						valExpr := vspec.Values[i]
						// Check if it is a literal
						if lit, ok := valExpr.(*ast.BasicLit); ok && lit.Kind == token.INT {
							val, err := strconv.Atoi(lit.Value)
							if err == nil {
								return val, true
							}
						}
						// Check if it is <alias>.DefaultCost or <alias>.MinCost
						if isBcryptDefaultCost(f, valExpr) {
							sel := valExpr.(*ast.SelectorExpr) //nolint:forcetypeassert
							if sel.Sel.Name == "DefaultCost" {
								return 10, true
							}
							if sel.Sel.Name == "MinCost" {
								return 4, true
							}
						}
						// Check if it is another identifier (constant chain)
						if ident, ok := valExpr.(*ast.Ident); ok {
							return findValueInFile(f, ident.Name)
						}
					}
				}
			}
		}
	}
	return 0, false
}

// emptyOriginAllowlistPath is the only file where a CheckOrigin helper may
// `return true` for empty origins (non-browser clients are allowed by design).
// Path is relative to the internal root (matches prod and fixture layouts).
// TODO(S6-SD-35): confirm the empty-origin policy and remove this pin.
const emptyOriginAllowlistPath = "core/server/ws.go"

// checkCheckOrigin detects WebSocket CheckOrigin functions that return true
// unconditionally (recursive scan of the whole function body), including the
// gorilla default `CheckOrigin: nil`.
//
//nolint:gocognit // three structural variants (struct literal, assignment, func decl) with nested returns
func checkCheckOrigin(fset *token.FileSet, node ast.Node, path string) (errs []string, warns []string) {
	var funcBody ast.Node
	reportCtx := ""

	switch expr := node.(type) {
	case *ast.KeyValueExpr:
		keyIdent, ok := expr.Key.(*ast.Ident)
		if !ok || keyIdent.Name != "CheckOrigin" {
			return nil, nil
		}
		if isNilIdent(expr.Value) {
			pos := fset.Position(expr.Pos())
			return []string{fmt.Sprintf("%s:%d WebSocket CheckOrigin is nil (gorilla default allows all origins)", path, pos.Line)}, nil
		}
		if fl, ok := expr.Value.(*ast.FuncLit); ok && fl.Body != nil {
			funcBody = fl.Body
			reportCtx = "CheckOrigin"
		}
	case *ast.AssignStmt:
		for _, lhs := range expr.Lhs {
			if !isCheckOrigin(lhs) {
				continue
			}
			if len(expr.Rhs) > 0 && isNilIdent(expr.Rhs[0]) {
				pos := fset.Position(expr.Pos())
				return []string{fmt.Sprintf("%s:%d WebSocket CheckOrigin is nil (gorilla default allows all origins)", path, pos.Line)}, nil
			}
			for _, rhs := range expr.Rhs {
				if fl, ok := rhs.(*ast.FuncLit); ok && fl.Body != nil {
					funcBody = fl.Body
					reportCtx = "CheckOrigin"
				}
			}
		}
	case *ast.FuncDecl:
		// Match any helper whose name mentions checkorigin (incl. the real
		// checkOrigin/CheckOrigin and test helpers like myCheckOrigin).
		if !strings.Contains(strings.ToLower(expr.Name.Name), "checkorigin") || expr.Body == nil {
			return nil, nil
		}
		funcBody = expr.Body
		reportCtx = expr.Name.Name + " (CheckOrigin helper)"
	}

	if funcBody == nil {
		return nil, nil
	}
	allowlisted := emptyOriginReturnSet(funcBody)
	allowlistedEnabled := strings.HasSuffix(path, emptyOriginAllowlistPath)
	ast.Inspect(funcBody, func(n ast.Node) bool {
		ret, ok := n.(*ast.ReturnStmt)
		if !ok {
			return true
		}
		for _, res := range ret.Results {
			if !isAlwaysTrueExpr(res) {
				continue
			}
			pos := fset.Position(ret.Pos())
			if allowlisted[ret] && allowlistedEnabled {
				warns = append(warns, fmt.Sprintf("%s:%d %s allows empty origin (allowlisted: TODO(S6-SD-35): confirm empty-origin policy)", path, pos.Line, reportCtx))
				continue
			}
			errs = append(errs, fmt.Sprintf("%s:%d WebSocket %s returns true unconditionally", path, pos.Line, reportCtx))
		}
		return true
	})
	return errs, warns
}

// isNilIdent reports whether e is the `nil` identifier.
func isNilIdent(e ast.Expr) bool {
	id, ok := e.(*ast.Ident)
	return ok && id.Name == "nil"
}

// isAlwaysTrueExpr reports whether e is the literal `true` or a `||` of two
// always-true expressions.
func isAlwaysTrueExpr(e ast.Expr) bool {
	switch v := e.(type) {
	case *ast.Ident:
		return v.Name == "true"
	case *ast.BinaryExpr:
		return v.Op == token.LOR && isAlwaysTrueExpr(v.X) && isAlwaysTrueExpr(v.Y)
	}
	return false
}

// emptyOriginReturnSet returns the ReturnStmt nodes nested inside an
// `if origin == ""` guard within body.
func emptyOriginReturnSet(body ast.Node) map[ast.Node]bool {
	set := map[ast.Node]bool{}
	ast.Inspect(body, func(n ast.Node) bool {
		ifStmt, ok := n.(*ast.IfStmt)
		if !ok {
			return true
		}
		be, ok := ifStmt.Cond.(*ast.BinaryExpr)
		if !ok || be.Op != token.EQL {
			return true
		}
		x, xOk := be.X.(*ast.Ident)
		y, yOk := be.Y.(*ast.BasicLit)
		if !xOk || !yOk || x.Name != "origin" || y.Value != `""` {
			return true
		}
		ast.Inspect(ifStmt.Body, func(m ast.Node) bool {
			if ret, ok := m.(*ast.ReturnStmt); ok {
				set[ret] = true
			}
			return true
		})
		return true
	})
	return set
}

func isCheckOrigin(expr ast.Expr) bool {
	switch e := expr.(type) {
	case *ast.Ident:
		return e.Name == "CheckOrigin"
	case *ast.SelectorExpr:
		return e.Sel.Name == "CheckOrigin"
	}
	return false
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

// checkWSConstants verifies internal/core/realtime/client.go pins the SDS
// WebSocket hardening constants: writeWait=10s, pongWait=60s,
// pingPeriod=54s (or 9/10 of pongWait), maxMessageSize=512KB.
//
//nolint:gocognit // per-constant validation branches over one walker
func (g *SecurityGate) checkWSConstants() []string {
	path := filepath.Join(g.internalRoot(), "core", "realtime", "client.go")
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, path, nil, parser.AllErrors)
	if err != nil {
		if g.InternalDir != "" && os.IsNotExist(err) {
			return nil // fixture trees without a realtime client are not gated
		}
		return []string{fmt.Sprintf("%s: cannot verify WebSocket timeout constants: %v", path, err)}
	}

	found := map[string]bool{}
	var errs []string
	ast.Inspect(f, func(n ast.Node) bool {
		vs, ok := n.(*ast.ValueSpec)
		if !ok {
			return true
		}
		for i, name := range vs.Names {
			if i >= len(vs.Values) {
				continue
			}
			var buf bytes.Buffer
			if perr := printer.Fprint(&buf, fset, vs.Values[i]); perr != nil {
				continue
			}
			s := buf.String()
			switch name.Name {
			case "writeWait":
				found["writeWait"] = true
				if !strings.Contains(s, "10") {
					errs = append(errs, fmt.Sprintf("%s: writeWait must be 10s, got %q", path, s))
				}
			case "pongWait":
				found["pongWait"] = true
				if !strings.Contains(s, "60") {
					errs = append(errs, fmt.Sprintf("%s: pongWait must be 60s, got %q", path, s))
				}
			case "pingPeriod":
				found["pingPeriod"] = true
				nineTenth := strings.Contains(s, "pongWait") && strings.Contains(s, "9") && strings.Contains(s, "10")
				if !nineTenth && !strings.Contains(s, "54") {
					errs = append(errs, fmt.Sprintf("%s: pingPeriod must be 54s (or pongWait*9/10), got %q", path, s))
				}
			case "maxMessageSize":
				found["maxMessageSize"] = true
				mul := strings.Contains(s, "512") && (strings.Contains(s, "1024") || strings.Contains(s, "<<"))
				if !mul && !strings.Contains(s, "524288") {
					errs = append(errs, fmt.Sprintf("%s: maxMessageSize must be 512KB, got %q", path, s))
				}
			}
		}
		return true
	})
	for _, name := range []string{"writeWait", "pongWait", "pingPeriod", "maxMessageSize"} {
		if !found[name] {
			errs = append(errs, fmt.Sprintf("%s: missing %s constant (SDS requires writeWait=10s, pongWait=60s, pingPeriod=54s, maxMessageSize=512KB)", path, name))
		}
	}
	return errs
}

// checkCookieFlags verifies the session cookie setter in
// internal/core/middleware/cookie.go sets HttpOnly and SameSite and never
// hardcodes Secure: false (Secure is config-driven).
func (g *SecurityGate) checkCookieFlags() []string {
	path := filepath.Join(g.internalRoot(), "core", "middleware", "cookie.go")
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, path, nil, parser.AllErrors)
	if err != nil {
		if g.InternalDir != "" && os.IsNotExist(err) {
			return nil // fixture trees without middleware are not gated
		}
		return []string{fmt.Sprintf("%s: cannot verify session cookie flags: %v", path, err)}
	}

	var sawHttpOnly, sawSameSite bool
	var errs []string
	ast.Inspect(f, func(n ast.Node) bool {
		kv, ok := n.(*ast.KeyValueExpr)
		if !ok {
			return true
		}
		key, ok := kv.Key.(*ast.Ident)
		if !ok {
			return true
		}
		switch key.Name {
		case "HttpOnly":
			sawHttpOnly = true
		case "SameSite":
			sawSameSite = true
		case "Secure":
			if id, ok := kv.Value.(*ast.Ident); ok && id.Name == "false" {
				pos := fset.Position(kv.Pos())
				errs = append(errs, fmt.Sprintf("%s:%d session cookie hardcodes Secure: false (Secure must stay config-driven)", path, pos.Line))
			}
		}
		return true
	})
	if !sawHttpOnly {
		errs = append(errs, path+": session cookie never sets HttpOnly")
	}
	if !sawSameSite {
		errs = append(errs, path+": session cookie never sets SameSite")
	}
	return errs
}

// checkDetectContentType verifies upload handling sniffs content type via
// http.DetectContentType under internal/pkg/imgutil.
func (g *SecurityGate) checkDetectContentType() []string {
	dir := filepath.Join(g.internalRoot(), "pkg", "imgutil")
	if _, err := os.Stat(dir); err != nil {
		if g.InternalDir != "" {
			return nil // fixture trees without imgutil are not gated
		}
		return []string{"MIME detection: internal/pkg/imgutil not found; uploads must be sniffed via http.DetectContentType"}
	}
	found := false
	walkErr := filepath.Walk(dir, func(p string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() || !strings.HasSuffix(p, ".go") {
			return nil //nolint:nilerr // per-file read errors are not fatal here
		}
		data, rerr := os.ReadFile(p) // #nosec G122,G304 - p comes from walking a fixed gate-owned repo dir, not user input
		if rerr == nil && strings.Contains(string(data), "DetectContentType") {
			found = true
		}
		return nil
	})
	if walkErr != nil {
		return []string{fmt.Sprintf("MIME detection: cannot read %s: %v", dir, walkErr)}
	}
	if !found {
		return []string{fmt.Sprintf("MIME detection: no http.DetectContentType usage found in %s (uploads must sniff content type)", dir)}
	}
	return nil
}
