// SQL-injection AST checks for SecurityGate: detects fmt.Sprintf and `+`
// string concatenation feeding database Exec/Query calls, with an allowlist
// for validated ?-placeholder builders and ORDER BY whitelist guidance.

package gates

import (
	"fmt"
	"go/ast"
	"go/token"
	"strings"
)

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
			// Allowlist known sanitization / placeholder function calls.
			if !isAllowedSQLCallExpr(v) {
				allAllowed = false
			}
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

// isAllowedSQLCallExpr reports whether a call expression calls a known-safe
// query fragment generator or sanitizer.
func isAllowedSQLCallExpr(call *ast.CallExpr) bool {
	switch fn := call.Fun.(type) {
	case *ast.Ident:
		return fn.Name == "sanitizeOrderBy" || fn.Name == "sanitizeOrder" || fn.Name == "placeholders"
	case *ast.SelectorExpr:
		return fn.Sel.Name == "sanitizeOrderBy" || fn.Sel.Name == "sanitizeOrder" || fn.Sel.Name == "placeholders"
	}
	return false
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

// sqlKeywords are the SQL DML keywords that indicate query construction.
var sqlKeywords = []string{"SELECT", "INSERT", "UPDATE", "DELETE"}

func containsSQLKeyword(s string) bool {
	upper := strings.ToUpper(s)
	for _, kw := range sqlKeywords {
		if strings.Contains(upper, kw) {
			return true
		}
	}
	return false
}
