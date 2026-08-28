// HTTP hardening AST checks for SecurityGate: session cookie flags and upload
// MIME detection (http.DetectContentType).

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
