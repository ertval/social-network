package gates

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSecurityGate_CookieFlagsDrift(t *testing.T) {
	dir := t.TempDir()
	sub := filepath.Join(dir, "core", "middleware")
	if err := os.MkdirAll(sub, 0o700); err != nil {
		t.Fatal(err)
	}
	code := `package middleware

type options struct {
	Secure   bool
	HttpOnly bool
	SameSite string
}

func newOpts() options {
	return options{
		Secure:   false,
		HttpOnly: true,
		SameSite: "Lax",
	}
}
`
	if err := os.WriteFile(filepath.Join(sub, "cookie.go"), []byte(code), 0o600); err != nil {
		t.Fatal(err)
	}

	g := &SecurityGate{InternalDir: dir}
	errs := g.checkCookieFlags()
	found := false
	for _, e := range errs {
		if strings.Contains(e, "hardcodes Secure: false") {
			found = true
		}
	}
	if !found {
		t.Errorf("expected Secure: false violation, got: %v", errs)
	}
}

func TestSecurityGate_CookieFlagsMissingHttpOnly(t *testing.T) {
	dir := t.TempDir()
	sub := filepath.Join(dir, "core", "middleware")
	if err := os.MkdirAll(sub, 0o700); err != nil {
		t.Fatal(err)
	}
	code := `package middleware

type options struct {
	Secure   bool
	SameSite string
}

func newOpts() options {
	return options{
		Secure:   true,
		SameSite: "Lax",
	}
}
`
	if err := os.WriteFile(filepath.Join(sub, "cookie.go"), []byte(code), 0o600); err != nil {
		t.Fatal(err)
	}

	g := &SecurityGate{InternalDir: dir}
	errs := g.checkCookieFlags()
	found := false
	for _, e := range errs {
		if strings.Contains(e, "never sets HttpOnly") {
			found = true
		}
	}
	if !found {
		t.Errorf("expected missing HttpOnly violation, got: %v", errs)
	}
}

func TestSecurityGate_MIMEDetectionMissing(t *testing.T) {
	dir := t.TempDir()
	sub := filepath.Join(dir, "pkg", "imgutil")
	if err := os.MkdirAll(sub, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sub, "detect.go"), []byte("package imgutil\n\nfunc sniff(b []byte) string { return \"\" }\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	g := &SecurityGate{InternalDir: dir}
	errs := g.checkDetectContentType()
	if len(errs) == 0 || !strings.Contains(errs[0], "no http.DetectContentType usage found") {
		t.Errorf("expected missing MIME detection violation, got: %v", errs)
	}
}
