package gates

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// frontendPkgJSON is a package.json fixture declaring every script the gate runs.
const frontendPkgJSON = `{
  "name": "frontend-test",
  "scripts": {
    "lint": "eslint .",
    "format:check": "prettier --check .",
    "type-check": "tsc --noEmit",
    "test": "vitest run"
  }
}`

// frontendPkgJSONNoTypeCheck omits the 'type-check' script, used to verify the
// script-existence preflight.
const frontendPkgJSONNoTypeCheck = `{
  "name": "frontend-test",
  "scripts": {
    "lint": "eslint .",
    "format:check": "prettier --check .",
    "test": "vitest run"
  }
}`

// writeFrontendFixture scaffolds <root>/frontend-next with the given package.json.
func writeFrontendFixture(t *testing.T, root, pkgJSON string) {
	t.Helper()
	dir := filepath.Join(root, "frontend-next")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "package.json"), []byte(pkgJSON), 0o600); err != nil {
		t.Fatal(err)
	}
}

// mockAllToolsAvailable makes every toolAvailable() check succeed, so tests are
// hermetic regardless of the host PATH.
func mockAllToolsAvailable() func(string) (string, error) {
	return func(string) (string, error) { return "/mock/bin/tool", nil }
}

func TestFrontendGate_Run(t *testing.T) {
	oldExec := ExecCommand
	oldLook := lookPath
	defer func() {
		ExecCommand = oldExec
		lookPath = oldLook
	}()
	ExecCommand = mockExecCommand
	lookPath = mockAllToolsAvailable()

	t.Setenv("MOCK_REV_FAIL", "1")

	g := &FrontendGate{}

	// Scenario 1: No frontend exists
	tmpDir := t.TempDir()
	t.Chdir(tmpDir)
	res := g.Run()
	if res.Status != "SKIP" {
		t.Errorf("expected skip when no frontend exists, got: %s", res.Status)
	}

	// Scenario 2: frontend-next exists with all required scripts, PASS
	tmpDir2 := t.TempDir()
	writeFrontendFixture(t, tmpDir2, frontendPkgJSON)
	t.Chdir(tmpDir2)

	t.Setenv("MOCK_FAIL", "0")
	res = g.Run()
	if res.Status != "PASS" {
		t.Errorf("expected PASS when frontend exists, got: %s (%s)", res.Status, res.Message)
	}

	// Scenario 3: frontend-next exists, all steps fail -> every step is reported
	t.Setenv("MOCK_FAIL", "1")
	res = g.Run()
	if res.Status != "FAIL" {
		t.Errorf("expected FAIL when frontend commands fail, got: %s (%s)", res.Status, res.Message)
	}
	if !strings.Contains(res.Message, "4/4 frontend check(s) failed") {
		t.Errorf("expected aggregated failure count in message, got: %s", res.Message)
	}
	for _, step := range []string{"lint", "format:check", "typecheck", "test"} {
		if !strings.Contains(res.Message, `step "`+step+`"`) {
			t.Errorf("expected failing step %q in message, got: %s", step, res.Message)
		}
	}
	if !strings.Contains(res.Message, "bun run type-check") {
		t.Errorf("expected typecheck step to run 'bun run type-check', got: %s", res.Message)
	}
}

func TestFrontendGate_BunMissing(t *testing.T) {
	oldExec := ExecCommand
	oldLook := lookPath
	defer func() {
		ExecCommand = oldExec
		lookPath = oldLook
	}()
	ExecCommand = mockExecCommand
	lookPath = func(name string) (string, error) {
		if name == "bun" {
			return "", exec.ErrNotFound
		}
		return oldLook(name)
	}

	t.Setenv("MOCK_REV_FAIL", "1")

	tmpDir := t.TempDir()
	writeFrontendFixture(t, tmpDir, frontendPkgJSON)
	t.Chdir(tmpDir)

	res := (&FrontendGate{}).Run()
	if res.Status != "FAIL" {
		t.Fatalf("expected FAIL when bun is missing, got: %s (%s)", res.Status, res.Message)
	}
	if !strings.Contains(res.Message, "bun not found") {
		t.Errorf("expected dedicated 'bun not found' message, got: %s", res.Message)
	}
	if strings.Contains(res.Message, "check failed") {
		t.Errorf("expected no generic '<step> check failed' misreport, got: %s", res.Message)
	}
}

func TestFrontendGate_MissingScript(t *testing.T) {
	oldExec := ExecCommand
	oldLook := lookPath
	defer func() {
		ExecCommand = oldExec
		lookPath = oldLook
	}()
	ExecCommand = mockExecCommand
	lookPath = mockAllToolsAvailable()

	t.Setenv("MOCK_REV_FAIL", "1")
	t.Setenv("MOCK_FAIL", "0")

	tmpDir := t.TempDir()
	writeFrontendFixture(t, tmpDir, frontendPkgJSONNoTypeCheck)
	t.Chdir(tmpDir)

	res := (&FrontendGate{}).Run()
	if res.Status != "FAIL" {
		t.Fatalf("expected FAIL when package.json is missing a required script, got: %s (%s)", res.Status, res.Message)
	}
	if !strings.Contains(res.Message, "missing required scripts") {
		t.Errorf("expected missing-script message, got: %s", res.Message)
	}
	if !strings.Contains(res.Message, `"type-check"`) || !strings.Contains(res.Message, `step "typecheck"`) {
		t.Errorf("expected message to name script 'type-check' (required by step 'typecheck'), got: %s", res.Message)
	}
	if strings.Contains(res.Message, "frontend check(s) failed") {
		t.Errorf("expected gate to fail before running any step, got: %s", res.Message)
	}
}

func TestFrontendGate_AggregatesMultipleFailures(t *testing.T) {
	oldExec := ExecCommand
	oldLook := lookPath
	defer func() {
		ExecCommand = oldExec
		lookPath = oldLook
	}()
	failScripts := map[string]bool{"lint": true, "test": true}
	ExecCommand = func(command string, args ...string) *exec.Cmd {
		if command == "bun" && len(args) == 2 && args[0] == "run" && failScripts[args[1]] {
			// #nosec G204 - test-only mock, args are the fixed step names above
			return exec.CommandContext(context.Background(), "sh", "-c", "echo 'simulated failure of "+args[1]+"'; exit 1")
		}
		return mockExecCommand(command, args...)
	}
	lookPath = mockAllToolsAvailable()

	t.Setenv("MOCK_REV_FAIL", "1")

	tmpDir := t.TempDir()
	writeFrontendFixture(t, tmpDir, frontendPkgJSON)
	t.Chdir(tmpDir)

	res := (&FrontendGate{}).Run()
	if res.Status != "FAIL" {
		t.Fatalf("expected FAIL when some steps fail, got: %s (%s)", res.Status, res.Message)
	}
	// Both failing steps must be reported, each with an output snippet.
	for _, step := range []string{"lint", "test"} {
		if !strings.Contains(res.Message, `step "`+step+`"`) {
			t.Errorf("expected failing step %q in message, got: %s", step, res.Message)
		}
		if !strings.Contains(res.Message, "simulated failure of "+step) {
			t.Errorf("expected output snippet for step %q in message, got: %s", step, res.Message)
		}
	}
	if !strings.Contains(res.Message, "2/4 frontend check(s) failed (lint, test)") {
		t.Errorf("expected aggregated summary '2/4 frontend check(s) failed (lint, test)', got: %s", res.Message)
	}
	// Passing steps must not be reported as failures.
	if strings.Contains(res.Message, "bun run format:check") || strings.Contains(res.Message, "bun run type-check") {
		t.Errorf("passing steps must not appear in failure details/debug, got: %s", res.Message)
	}
}

func TestFrontendGate_UsesGitRepoRoot(t *testing.T) {
	oldExec := ExecCommand
	oldLook := lookPath
	defer func() {
		ExecCommand = oldExec
		lookPath = oldLook
	}()

	gitRoot := t.TempDir()
	writeFrontendFixture(t, gitRoot, frontendPkgJSON)

	// cwd intentionally has no frontend: the gate must discover it via GitRepoRoot.
	emptyDir := t.TempDir()
	t.Chdir(emptyDir)

	ExecCommand = func(command string, args ...string) *exec.Cmd {
		if command == "git" && len(args) == 2 && args[0] == "rev-parse" && args[1] == "--show-toplevel" {
			// #nosec G204 - test-only mock, gitRoot is a t.TempDir() fixture
			return exec.CommandContext(context.Background(), "sh", "-c", fmt.Sprintf("echo %q", gitRoot))
		}
		return mockExecCommand(command, args...)
	}
	lookPath = mockAllToolsAvailable()

	t.Setenv("MOCK_FAIL", "0")

	res := (&FrontendGate{}).Run()
	if res.Status != "PASS" {
		t.Fatalf("expected PASS when the frontend is discovered via GitRepoRoot, got: %s (%s)", res.Status, res.Message)
	}
}
