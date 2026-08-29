package gates

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSecurityGate_WSConstantsDrift(t *testing.T) {
	dir := t.TempDir()
	sub := filepath.Join(dir, "core", "realtime")
	if err := os.MkdirAll(sub, 0o700); err != nil {
		t.Fatal(err)
	}
	code := `package realtime

import "time"

const (
	writeWait      = 10 * time.Second
	pongWait       = 60 * time.Second
	pingPeriod     = (60 * 9) / 10 * time.Second
	maxMessageSize = 4096
)
`
	if err := os.WriteFile(filepath.Join(sub, "client.go"), []byte(code), 0o600); err != nil {
		t.Fatal(err)
	}

	g := &SecurityGate{InternalDir: dir}
	errs := g.checkWSConstants()
	found := false
	for _, e := range errs {
		if strings.Contains(e, "maxMessageSize must be 512KB") {
			found = true
		}
	}
	if !found {
		t.Errorf("expected maxMessageSize drift violation, got: %v", errs)
	}
}

func TestSecurityGate_CheckOrigin(t *testing.T) {
	dir := t.TempDir()
	code := `package ws
import "github.com/gorilla/websocket"
var upgrader = websocket.Upgrader{
	CheckOrigin: func(r *http.Request) bool {
		return true
	},
}
`
	if err := os.WriteFile(filepath.Join(dir, "ws.go"), []byte(code), 0o600); err != nil {
		t.Fatal(err)
	}

	g := &SecurityGate{InternalDir: dir}
	errs, _ := g.runASTChecks()
	if len(errs) == 0 {
		t.Error("expected WebSocket CheckOrigin violation, got none")
	}
	if !strings.Contains(errs[0], "WebSocket CheckOrigin returns true unconditionally") {
		t.Errorf("expected message to mention CheckOrigin, got: %s", errs[0])
	}
}

func TestSecurityGate_CheckOriginAssignmentAndDecl(t *testing.T) {
	dir := t.TempDir()
	code := `package ws
func init() {
	upgrader.CheckOrigin = func(r *http.Request) bool {
		return true
	}
}
func myCheckOrigin(r *http.Request) bool {
	return true
}
`
	if err := os.WriteFile(filepath.Join(dir, "ws.go"), []byte(code), 0o600); err != nil {
		t.Fatal(err)
	}

	g := &SecurityGate{InternalDir: dir}
	errs, _ := g.runASTChecks()
	if len(errs) < 2 {
		t.Errorf("expected at least 2 WebSocket CheckOrigin violations (assignment + func decl), got %d: %v", len(errs), errs)
	}
}

func TestSecurityGate_NestedCheckOriginReturnTrue(t *testing.T) {
	dir := t.TempDir()
	code := `package ws

func checkOrigin(r *http.Request) bool {
	if r.Host == "evil" {
		return true
	}
	return false
}
`
	if err := os.WriteFile(filepath.Join(dir, "ws.go"), []byte(code), 0o600); err != nil {
		t.Fatal(err)
	}

	g := &SecurityGate{InternalDir: dir}
	errs, _ := g.runASTChecks()
	if len(errs) == 0 {
		t.Error("expected nested CheckOrigin return true violation, got none")
	}
}

func TestSecurityGate_CheckOriginLogicalORTrue(t *testing.T) {
	dir := t.TempDir()
	code := `package ws

func checkOrigin(r *http.Request) bool {
	return r.Host == "example.com" || true
}
`
	if err := os.WriteFile(filepath.Join(dir, "ws.go"), []byte(code), 0o600); err != nil {
		t.Fatal(err)
	}

	g := &SecurityGate{InternalDir: dir}
	errs, _ := g.runASTChecks()
	if len(errs) == 0 {
		t.Error("expected CheckOrigin return ... || true violation, got none")
	}
}

func TestSecurityGate_CheckOriginNil(t *testing.T) {
	dir := t.TempDir()
	code := `package ws

var upgrader = websocket.Upgrader{
	CheckOrigin: nil,
}
`
	if err := os.WriteFile(filepath.Join(dir, "ws.go"), []byte(code), 0o600); err != nil {
		t.Fatal(err)
	}

	g := &SecurityGate{InternalDir: dir}
	errs, _ := g.runASTChecks()
	if len(errs) == 0 || !strings.Contains(errs[0], "CheckOrigin is nil") {
		t.Errorf("expected CheckOrigin nil violation, got: %v", errs)
	}
}

func TestSecurityGate_EmptyOriginAllowlistWarns(t *testing.T) {
	dir := t.TempDir()
	code := `package ws

func checkOrigin(origin string) bool {
	if origin == "" {
		return true
	}
	return false
}
`
	sub := filepath.Join(dir, "core", "server")
	if err := os.MkdirAll(sub, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sub, "ws.go"), []byte(code), 0o600); err != nil {
		t.Fatal(err)
	}

	g := &SecurityGate{InternalDir: dir}
	errs, warns := g.runASTChecks()
	for _, e := range errs {
		if strings.Contains(e, "returns true unconditionally") && strings.Contains(e, filepath.Join("core", "server", "ws.go")) {
			t.Errorf("allowlisted empty-origin branch must not fail: %v", errs)
		}
	}
	found := false
	for _, w := range warns {
		if strings.Contains(w, "allows empty origin") {
			found = true
		}
	}
	if !found {
		t.Errorf("expected empty-origin allowlist warning, got errs=%v warns=%v", errs, warns)
	}
}
