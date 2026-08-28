// Bcrypt cost AST checks for SecurityGate: verifies every
// bcrypt.GenerateFromPassword call uses a cost >= 12, including aliased
// bcrypt imports, inline literals and same-file const resolution.

package gates

import (
	"fmt"
	"go/ast"
	"go/token"
	"strconv"
	"strings"
)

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
