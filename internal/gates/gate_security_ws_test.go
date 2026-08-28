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
