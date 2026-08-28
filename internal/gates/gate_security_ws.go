// WebSocket security AST checks for SecurityGate: recursive CheckOrigin
// verification (incl. the gorilla nil default) and SDS timeout/size constant
// verification for internal/core/realtime/client.go.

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
	"strings"
)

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

// isAlwaysTrueExpr reports whether e is the literal `true`, a `||` where
// either operand is always-true, or a `&&` where both operands are always-true.
func isAlwaysTrueExpr(e ast.Expr) bool {
	switch v := e.(type) {
	case *ast.Ident:
		return v.Name == "true"
	case *ast.BinaryExpr:
		if v.Op == token.LOR {
			return isAlwaysTrueExpr(v.X) || isAlwaysTrueExpr(v.Y)
		}
		if v.Op == token.LAND {
			return isAlwaysTrueExpr(v.X) && isAlwaysTrueExpr(v.Y)
		}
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
