package gates

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestLintGate_Run(t *testing.T) {
	oldExec := ExecCommand
	oldLook := lookPath
	defer func() {
		ExecCommand = oldExec
		lookPath = oldLook
	}()
	ExecCommand = mockExecCommand

	g := &LintGate{MaxLines: 10000, Dirs: []string{"."}}

	// 1. Tool available (golangci-lint), PASS
	lookPath = func(name string) (string, error) {
		if name == "golangci-lint" {
			return name, nil
		}
		return "", os.ErrNotExist
	}
	t.Setenv("MOCK_FAIL", "0")
	res := g.Run()
	if res.Status != "PASS" {
		t.Errorf("expected lint PASS (golangci-lint), got: %s (%s)", res.Status, res.Message)
	}

	// 2. Tool available (golangci-lint), FAIL
	t.Setenv("MOCK_FAIL", "1")
	res = g.Run()
	if res.Status != "FAIL" {
		t.Errorf("expected lint FAIL (golangci-lint), got: %s (%s)", res.Status, res.Message)
	}

	// 3. Fallbacks (staticcheck + go vet), PASS
	lookPath = func(name string) (string, error) {
		if name == "staticcheck" || name == "go" {
			return name, nil
		}
		return "", os.ErrNotExist
	}
	t.Setenv("MOCK_FAIL", "0")
	res = g.Run()
	if res.Status != "PASS" {
		t.Errorf("expected lint PASS (fallbacks), got: %s (%s)", res.Status, res.Message)
	}

	// 4. Fallbacks, FAIL
	t.Setenv("MOCK_FAIL", "1")
	res = g.Run()
	if res.Status != "FAIL" {
		t.Errorf("expected lint FAIL (fallbacks), got: %s (%s)", res.Status, res.Message)
	}
}

func TestLintGate_DefaultMaxLinesIs500(t *testing.T) {
	// S6-SD-35: the gate default must match the registered MaxLines=500 in
	// cmd/gates/main.go (it previously drifted at 300).
	if DefaultMaxLines != 500 {
		t.Fatalf("DefaultMaxLines = %d, want 500", DefaultMaxLines)
	}

	dir := t.TempDir()

	oldLook := lookPath
	oldExec := ExecCommand
	defer func() {
		lookPath = oldLook
		ExecCommand = oldExec
	}()
	lookPath = func(name string) (string, error) { return "", os.ErrNotExist }
	ExecCommand = mockExecCommand

	// 590 lines: between 550 (500*1.1) and 600 (500*1.2) → WARNING band → PASS.
	// Under the old default of 300 this file (>360) would have FAILED.
	warnContent := strings.Repeat("line\n", 590)
	if err := os.WriteFile(filepath.Join(dir, "warn.go"), []byte(warnContent), 0o600); err != nil {
		t.Fatal(err)
	}

	g := &LintGate{Dirs: []string{dir}} // zero MaxLines → DefaultMaxLines
	res := g.Run()
	if res.Status != "PASS" {
		t.Errorf("expected PASS with 590-line file under default 500 (warn band), got: %s (%s)", res.Status, res.Message)
	}
	if !strings.Contains(res.Message, "WARNING") || !strings.Contains(res.Message, "warn.go (590 lines)") {
		t.Errorf("expected warning naming the 590-line file, got: %s", res.Message)
	}

	// 610 lines: over 600 (500*1.2) → FAIL.
	failContent := strings.Repeat("line\n", 610)
	if err := os.WriteFile(filepath.Join(dir, "fail.go"), []byte(failContent), 0o600); err != nil {
		t.Fatal(err)
	}
	res = g.Run()
	if res.Status != "FAIL" {
		t.Errorf("expected FAIL with 610-line file under default 500 (>600), got: %s (%s)", res.Status, res.Message)
	}
	if !strings.Contains(res.Message, "exceeding maximum line limit") {
		t.Errorf("expected line limit error, got: %s", res.Message)
	}
}

func TestLintGate_FallbacksUseDirs(t *testing.T) {
	oldExec := ExecCommand
	oldLook := lookPath
	defer func() {
		ExecCommand = oldExec
		lookPath = oldLook
	}()
	// golangci-lint absent so the staticcheck/go vet fallback path runs.
	lookPath = func(name string) (string, error) {
		if name == "golangci-lint" {
			return "", os.ErrNotExist
		}
		return name, nil
	}

	var calls [][]string
	ExecCommand = func(command string, args ...string) *exec.Cmd {
		calls = append(calls, append([]string{command}, args...))
		return exec.CommandContext(context.Background(), "true")
	}

	// Custom Dirs must drive the fallbacks too (S6-SD-35: they previously used
	// the global NewPkgs and ignored g.Dirs).
	g := &LintGate{MaxLines: 10000, Dirs: []string{"."}}
	g.Run()
	var vetArgs, staticcheckArgs []string
	for _, c := range calls {
		switch c[0] {
		case "go":
			vetArgs = c[1:]
		case "staticcheck":
			staticcheckArgs = c[1:]
		}
	}
	if len(vetArgs) < 2 || vetArgs[0] != "vet" || vetArgs[len(vetArgs)-1] != "./..." {
		t.Errorf("expected 'go vet ... ./...' derived from Dirs, got: %v", vetArgs)
	}
	if len(staticcheckArgs) == 0 || staticcheckArgs[len(staticcheckArgs)-1] != "./..." {
		t.Errorf("expected staticcheck package pattern ./... derived from Dirs, got: %v", staticcheckArgs)
	}

	// Default (no Dirs): NewDirs maps 1:1 onto NewPkgs, so coverage is unchanged.
	calls = nil
	g2 := &LintGate{MaxLines: 10000}
	g2.Run()
	vetArgs = nil
	for _, c := range calls {
		if c[0] == "go" {
			vetArgs = c[1:]
		}
	}
	if len(vetArgs) < 2 || vetArgs[0] != "vet" {
		t.Fatalf("expected 'go vet' invocation, got: %v", vetArgs)
	}
	joined := strings.Join(vetArgs, " ")
	if !strings.Contains(joined, "./internal/user/...") || !strings.Contains(joined, "./cmd/server/...") {
		t.Errorf("expected NewDirs-derived package patterns (1:1 with NewPkgs), got: %v", vetArgs)
	}
}

func TestLintGate_LineLimit(t *testing.T) {
	// Use a small explicit limit (not the 500 default) so any repo file trips it
	g := &LintGate{MaxLines: 10, Dirs: []string{"."}}

	// Mock lookPath to do nothing
	oldLook := lookPath
	defer func() { lookPath = oldLook }()
	lookPath = func(name string) (string, error) {
		return "", os.ErrNotExist
	}

	res := g.Run()
	if res.Status != "FAIL" {
		t.Errorf("expected FAIL due to line limit, got: %s (%s)", res.Status, res.Message)
	}
	if !strings.Contains(res.Message, "exceeding maximum line limit") {
		t.Errorf("expected error message to mention line limit, got: %s", res.Message)
	}
}

func TestLintGate_CheckLineLimitsVariants(t *testing.T) {
	dir := t.TempDir()

	// File at warning threshold (340 lines for limit 300: 300*1.1=330, 300*1.2=360)
	warnContent := strings.Repeat("line\n", 340)
	if err := os.WriteFile(filepath.Join(dir, "warn.go"), []byte(warnContent), 0o600); err != nil {
		t.Fatal(err)
	}

	// File at fail threshold (400 lines)
	failContent := strings.Repeat("line\n", 400)
	if err := os.WriteFile(filepath.Join(dir, "fail.go"), []byte(failContent), 0o600); err != nil {
		t.Fatal(err)
	}

	// File that passes (100 lines)
	passContent := strings.Repeat("line\n", 100)
	if err := os.WriteFile(filepath.Join(dir, "pass.go"), []byte(passContent), 0o600); err != nil {
		t.Fatal(err)
	}

	oldLook := lookPath
	oldExec := ExecCommand
	defer func() {
		lookPath = oldLook
		ExecCommand = oldExec
	}()
	lookPath = func(name string) (string, error) { return "", os.ErrNotExist }
	// Mock ExecCommand too: the fallback go vet would otherwise really run
	// against the temp dir pattern (no packages there) and fail the gate.
	ExecCommand = mockExecCommand

	// Explicit 300 limit (threshold exercise, not the default; see
	// TestLintGate_DefaultMaxLinesIs500 for the default): 300*1.1=330 warn, 300*1.2=360 fail
	g := &LintGate{MaxLines: 300, Dirs: []string{dir}}
	res := g.Run()
	// Should FAIL due to the 400-line file exceeding 360 (300*1.2)
	if res.Status != "FAIL" {
		t.Errorf("expected FAIL due to line limits, got: %s (%s)", res.Status, res.Message)
	}
	if !strings.Contains(res.Message, "exceeding maximum line limit") {
		t.Errorf("expected message about line limit, got: %s", res.Message)
	}
}

func TestLintGate_EmptyDir(t *testing.T) {
	dir := t.TempDir()

	oldLook := lookPath
	oldExec := ExecCommand
	defer func() {
		lookPath = oldLook
		ExecCommand = oldExec
	}()
	lookPath = func(name string) (string, error) {
		return "", os.ErrNotExist
	}
	// Mock ExecCommand: fallback go vet must not really run against the
	// empty temp dir pattern (no packages there).
	ExecCommand = mockExecCommand

	g := &LintGate{MaxLines: 300, Dirs: []string{dir}}
	res := g.Run()
	if res.Status != "PASS" {
		t.Errorf("expected PASS for empty dir, got: %s (%s)", res.Status, res.Message)
	}
}

func TestCountLines_Error(t *testing.T) {
	_, err := countLines("/nonexistent-file-path")
	if err == nil {
		t.Error("expected error for nonexistent file")
	}
}
