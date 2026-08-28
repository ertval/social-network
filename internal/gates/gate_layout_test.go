package gates

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// writeCompleteSlice builds a fully complete vertical slice fixture for the
// named feature under dir (transport/ws.go included for websocket features)
// and returns the feature dir path.
func writeCompleteSlice(t *testing.T, dir, name string) string {
	t.Helper()
	featureDir := filepath.Join(dir, name)
	for _, sub := range []string{"commands", "queries", "transport", "store"} {
		if err := os.MkdirAll(filepath.Join(featureDir, sub), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	files := map[string]string{
		filepath.Join(featureDir, name+".go"):             "package " + name + "\n",
		filepath.Join(featureDir, "commands", "do.go"):    "package commands\n",
		filepath.Join(featureDir, "queries", "get.go"):    "package queries\n",
		filepath.Join(featureDir, "transport", "http.go"): "package transport\n",
		filepath.Join(featureDir, "store", "sqlite.go"):   "package store\n",
	}
	if wsFeatures[name] {
		files[filepath.Join(featureDir, "transport", "ws.go")] = "package transport\n"
	}
	for path, content := range files {
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return featureDir
}

func TestLayoutGate_Empty(t *testing.T) {
	dir := t.TempDir()
	// No feature dirs → PASS (or SKIP)
	g := &LayoutGate{InternalDir: dir}
	result := g.Run()
	if result.Status != "PASS" {
		t.Errorf("expected PASS for empty dir, got %s: %s", result.Status, result.Message)
	}
}

func TestLayoutGate_CompleteStructure(t *testing.T) {
	dir := t.TempDir()
	writeCompleteSlice(t, dir, "user") // non-ws feature
	writeCompleteSlice(t, dir, "chat") // ws feature, ws.go present

	g := &LayoutGate{InternalDir: dir}
	result := g.Run()
	if result.Status != "PASS" {
		t.Errorf("expected PASS, got %s: %s", result.Status, result.Message)
	}
	if !strings.Contains(result.Message, "status: OK - all active features") {
		t.Errorf("expected clean PASS message, got: %s", result.Message)
	}
	if strings.Contains(result.Message, "TODO(S6-SD-35)") {
		t.Errorf("complete slices must not be pinned as warnings: %s", result.Message)
	}
}

// TestLayoutGate_IncompleteWithoutMarkerWarns codifies the S6-SD-35 remediation:
// an incomplete slice WITHOUT a .feature-slice marker is pinned as a warning
// (PASS with warning) instead of the old FAIL.
func TestLayoutGate_IncompleteWithoutMarkerWarns(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "user"), 0o700); err != nil {
		t.Fatal(err)
	}

	g := &LayoutGate{InternalDir: dir}
	result := g.Run()
	if result.Status != "PASS" {
		t.Errorf("expected PASS with warning for unmarked incomplete slice, got %s: %s", result.Status, result.Message)
	}
	if !strings.Contains(result.Message, "TODO(S6-SD-35)") {
		t.Errorf("expected TODO(S6-SD-35) pin in warning, got: %s", result.Message)
	}
	for _, want := range []string{"user.go", "commands/", "queries/", "transport/http.go", "store/sqlite.go"} {
		if !strings.Contains(result.Message, want) {
			t.Errorf("expected warning to name missing item %q, got: %s", want, result.Message)
		}
	}
}

// TestLayoutGate_PartialSlice covers partial slices (3/4 dirs, or placeholder-
// only content) without and with the marker: no marker → PASS with warning
// naming the missing items; with marker → FAIL (explicit opt-in to
// completeness enforcement).
func TestLayoutGate_PartialSlice(t *testing.T) {
	cases := []struct {
		name        string
		marker      bool
		gitkeepOnly bool // queries dir holds only a .gitkeep instead of being absent
		wantStatus  string
		wantMsg     string
	}{
		{name: "missing queries dir without marker warns", marker: false, wantStatus: "PASS", wantMsg: "queries/ (missing)"},
		{name: "gitkeep-only queries dir without marker warns", marker: false, gitkeepOnly: true, wantStatus: "PASS", wantMsg: "queries/ (no non-test .go files)"},
		{name: "missing queries dir with marker fails", marker: true, wantStatus: "FAIL", wantMsg: "explicit opt-in"},
		{name: "gitkeep-only queries dir with marker fails", marker: true, gitkeepOnly: true, wantStatus: "FAIL", wantMsg: "explicit opt-in"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			featureDir := writeCompleteSlice(t, dir, "user")
			queries := filepath.Join(featureDir, "queries")
			if err := os.RemoveAll(queries); err != nil {
				t.Fatal(err)
			}
			if tc.gitkeepOnly {
				if err := os.MkdirAll(queries, 0o700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(queries, ".gitkeep"), nil, 0o600); err != nil {
					t.Fatal(err)
				}
			}
			if tc.marker {
				if err := os.WriteFile(filepath.Join(featureDir, featureMarker), nil, 0o600); err != nil {
					t.Fatal(err)
				}
			}

			g := &LayoutGate{InternalDir: dir}
			result := g.Run()
			if result.Status != tc.wantStatus {
				t.Errorf("expected %s, got %s: %s", tc.wantStatus, result.Status, result.Message)
			}
			if !strings.Contains(result.Message, tc.wantMsg) {
				t.Errorf("expected message to contain %q, got: %s", tc.wantMsg, result.Message)
			}
		})
	}
}

// TestLayoutGate_CommandsFileFails: a file named where a directory is expected
// FAILs regardless of any .feature-slice marker.
func TestLayoutGate_CommandsFileFails(t *testing.T) {
	for _, marker := range []bool{false, true} {
		dir := t.TempDir()
		featureDir := writeCompleteSlice(t, dir, "user")
		if err := os.RemoveAll(filepath.Join(featureDir, "commands")); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(featureDir, "commands"), []byte("not a dir"), 0o600); err != nil {
			t.Fatal(err)
		}
		if marker {
			if err := os.WriteFile(filepath.Join(featureDir, featureMarker), nil, 0o600); err != nil {
				t.Fatal(err)
			}
		}

		g := &LayoutGate{InternalDir: dir}
		result := g.Run()
		if result.Status != "FAIL" {
			t.Errorf("marker=%v: expected FAIL for file-where-dir, got %s: %s", marker, result.Status, result.Message)
		}
		if !strings.Contains(result.Message, "commands exists but is a file, not a directory") {
			t.Errorf("marker=%v: expected file-not-dir finding, got: %s", marker, result.Message)
		}
	}
}

// TestLayoutGate_UnknownDirSkipped: dirs not in the knownFeatures allowlist
// and without a marker (e.g. mocks, core) are skipped from the gate entirely —
// the gate still PASSes overall.
func TestLayoutGate_UnknownDirSkipped(t *testing.T) {
	dir := t.TempDir()
	// Unknown dirs with no slice structure at all must not fail the gate.
	if err := os.MkdirAll(filepath.Join(dir, "mocks", "deep"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "core"), 0o700); err != nil {
		t.Fatal(err)
	}

	g := &LayoutGate{InternalDir: dir}
	result := g.Run()
	if result.Status != "PASS" {
		t.Errorf("expected PASS (unknown dirs skipped), got %s: %s", result.Status, result.Message)
	}
	for _, want := range []string{"skipped (not feature slices)", "mocks", "core"} {
		if !strings.Contains(result.Message, want) {
			t.Errorf("expected message to contain %q, got: %s", want, result.Message)
		}
	}
}

// TestLayoutGate_WsTransportRules: chat/group require transport/ws.go; any
// other feature must NOT have one (extra ws.go → FAIL regardless of marker).
//
//nolint:gocognit // table-style subtests over three features
func TestLayoutGate_WsTransportRules(t *testing.T) {
	t.Run("chat with ws.go passes clean", func(t *testing.T) {
		dir := t.TempDir()
		writeCompleteSlice(t, dir, "chat")
		g := &LayoutGate{InternalDir: dir}
		result := g.Run()
		if result.Status != "PASS" || strings.Contains(result.Message, "ws.go") {
			t.Errorf("expected clean PASS for complete chat, got %s: %s", result.Status, result.Message)
		}
	})

	t.Run("chat missing ws.go without marker warns", func(t *testing.T) {
		dir := t.TempDir()
		featureDir := writeCompleteSlice(t, dir, "chat")
		if err := os.Remove(filepath.Join(featureDir, "transport", "ws.go")); err != nil {
			t.Fatal(err)
		}
		g := &LayoutGate{InternalDir: dir}
		result := g.Run()
		if result.Status != "PASS" {
			t.Errorf("expected PASS with warning for chat missing ws.go, got %s: %s", result.Status, result.Message)
		}
		if !strings.Contains(result.Message, "transport/ws.go (missing or empty)") {
			t.Errorf("expected warning naming transport/ws.go, got: %s", result.Message)
		}
	})

	t.Run("chat missing ws.go with marker fails", func(t *testing.T) {
		dir := t.TempDir()
		featureDir := writeCompleteSlice(t, dir, "chat")
		if err := os.Remove(filepath.Join(featureDir, "transport", "ws.go")); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(featureDir, featureMarker), nil, 0o600); err != nil {
			t.Fatal(err)
		}
		g := &LayoutGate{InternalDir: dir}
		result := g.Run()
		if result.Status != "FAIL" {
			t.Errorf("expected FAIL for marked chat missing ws.go, got %s: %s", result.Status, result.Message)
		}
	})

	t.Run("user with unexpected ws.go fails regardless of marker", func(t *testing.T) {
		for _, marker := range []bool{false, true} {
			dir := t.TempDir()
			featureDir := writeCompleteSlice(t, dir, "user")
			if err := os.WriteFile(filepath.Join(featureDir, "transport", "ws.go"), []byte("package transport\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			if marker {
				if err := os.WriteFile(filepath.Join(featureDir, featureMarker), nil, 0o600); err != nil {
					t.Fatal(err)
				}
			}
			g := &LayoutGate{InternalDir: dir}
			result := g.Run()
			if result.Status != "FAIL" {
				t.Errorf("marker=%v: expected FAIL for unexpected ws.go in user, got %s: %s", marker, result.Status, result.Message)
			}
			if !strings.Contains(result.Message, "websocket") {
				t.Errorf("marker=%v: expected websocket finding, got: %s", marker, result.Message)
			}
		}
	})
}

func TestLayoutGate_Errors(t *testing.T) {
	g := &LayoutGate{InternalDir: "/nonexistent"}
	res := g.Run()
	if res.Status != "SKIP" {
		t.Errorf("expected SKIP for nonexistent dir, got: %s", res.Status)
	}
}
