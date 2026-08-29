/*
Guard against duplicate test execution: a top-level Test* function must not
invoke another top-level Test* function of the same package. The Go test
runner discovers every Test* declaration independently, so a wrapper like

	func TestAuditCompliance(t *testing.T) {
		t.Run("...", TestAuditCompliance_Auth)
	}

executes the wrapped suite twice per `go test` run (once as a subtest, once
as its own top-level test). This regression was the single largest cost in
the go-test verification gate (~107s of duplicated end-to-end work).
*/

package bootstrap

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"strings"
	"testing"
)

// TestNoTestFunctionWrappers parses every *_test.go file in this package and
// fails when a Test* function's body calls another declared Test* function
// (directly or as a t.Run argument), which the test runner would execute a
// second time as an independent top-level test.
func TestNoTestFunctionWrappers(t *testing.T) {
	fset := token.NewFileSet()
	pkgs, err := parser.ParseDir(fset, ".", func(fi fs.FileInfo) bool {
		return strings.HasSuffix(fi.Name(), "_test.go")
	}, parser.ParseComments)
	if err != nil {
		t.Fatalf("parse test files: %v", err)
	}

	for _, pkg := range pkgs {
		testFuncs := map[string]bool{}
		for _, file := range pkg.Files {
			for _, decl := range file.Decls {
				if fn, ok := decl.(*ast.FuncDecl); ok && fn.Recv == nil && strings.HasPrefix(fn.Name.Name, "Test") {
					testFuncs[fn.Name.Name] = true
				}
			}
		}

		for path, file := range pkg.Files {
			for _, decl := range file.Decls {
				fn, ok := decl.(*ast.FuncDecl)
				if !ok || fn.Recv != nil || !strings.HasPrefix(fn.Name.Name, "Test") {
					continue
				}
				for _, ref := range collectTestRefs(fn, testFuncs) {
					pos := fset.Position(ref.Pos())
					t.Errorf("%s: %s references test %s, which also runs as its own top-level test (duplicated execution)",
						pos, fn.Name.Name, ref.Name)
				}
			}
			_ = path
		}
	}
}

// collectTestRefs walks fn's body and returns every identifier that names a
// declared test function. Test functions may be duplicated either by direct
// invocation or by being passed as a t.Run argument, so any reference to a
// Test* identifier inside another test's body counts.
func collectTestRefs(fn *ast.FuncDecl, testFuncs map[string]bool) []*ast.Ident {
	var found []*ast.Ident
	ast.Inspect(fn.Body, func(n ast.Node) bool {
		ident, ok := n.(*ast.Ident)
		if !ok || !testFuncs[ident.Name] {
			return true
		}
		found = append(found, ident)
		return true
	})
	return found
}
