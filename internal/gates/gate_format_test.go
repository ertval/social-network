package gates

import (
	"context"
	"errors"
	"os/exec"
	"strings"
	"testing"
)

func TestFormatGate_Run(t *testing.T) {
	oldExec := ExecCommand
	oldLook := lookPath
	defer func() {
		ExecCommand = oldExec
		lookPath = oldLook
	}()
	ExecCommand = mockExecCommand

	g := &FormatGate{}

	// 1. Tools available, PASS
	lookPath = func(name string) (string, error) { return name, nil }
	t.Setenv("MOCK_FAIL", "0")
	res := g.Run()
	if res.Status != "PASS" {
		t.Errorf("expected format PASS, got: %s (%s)", res.Status, res.Message)
	}
	if !strings.Contains(res.Message, "gofumpt + goimports") {
		t.Errorf("expected both tools listed as verification detail, got: %s", res.Message)
	}

	// 2. Tools available, gofumpt/goimports report unformatted files (exit 0 +
	// file list, as real `-l` runs behave) — violation output must be surfaced
	t.Setenv("MOCK_FAIL", "0")
	ExecCommand = func(command string, args ...string) *exec.Cmd {
		return exec.CommandContext(context.Background(), "sh", "-c", "printf 'main.go\\nutils.go\\n'")
	}
	res = g.Run()
	if res.Status != "FAIL" {
		t.Errorf("expected format FAIL on violations, got: %s (%s)", res.Status, res.Message)
	}
	if !strings.Contains(res.Message, "gofumpt found unformatted files") {
		t.Errorf("expected gofumpt violation message, got: %s", res.Message)
	}
	if !strings.Contains(res.Message, "main.go") {
		t.Errorf("expected offending file name from tool output, got: %s", res.Message)
	}

	// 2b. Tool exits non-zero → execution error path also FAILs
	ExecCommand = mockExecCommand
	t.Setenv("MOCK_FAIL", "1")
	res = g.Run()
	if res.Status != "FAIL" {
		t.Errorf("expected format FAIL on tool error, got: %s (%s)", res.Status, res.Message)
	}

	// 3. gofumpt missing → FAIL (S6-SD-35: no gofmt fallback PASS)
	lookPath = func(name string) (string, error) {
		if name == "gofumpt" {
			return "", errors.New("not found")
		}
		return name, nil
	}
	t.Setenv("MOCK_FAIL", "0")
	res = g.Run()
	if res.Status != "FAIL" {
		t.Errorf("expected FAIL when gofumpt is missing, got: %s (%s)", res.Status, res.Message)
	}
	if !strings.Contains(res.Message, "format tool not found: gofumpt") {
		t.Errorf("expected missing-tool message, got: %s", res.Message)
	}
	if strings.Contains(res.Message, "gofmt (fallback)") {
		t.Errorf("gofmt fallback path must be gone, got: %s", res.Message)
	}

	// 4. goimports missing → FAIL (S6-SD-35: no silent skip)
	lookPath = func(name string) (string, error) {
		if name == "goimports" {
			return "", errors.New("not found")
		}
		return name, nil
	}
	res = g.Run()
	if res.Status != "FAIL" {
		t.Errorf("expected FAIL when goimports is missing, got: %s (%s)", res.Status, res.Message)
	}
	if !strings.Contains(res.Message, "format tool not found: goimports") {
		t.Errorf("expected missing-tool message, got: %s", res.Message)
	}
}

func TestTruncateTail(t *testing.T) {
	short := "a.go\nb.go\n"
	if got := truncateTail(short, maxFormatOutputChars); got != short {
		t.Errorf("expected short output untouched, got %q", got)
	}

	long := strings.Repeat("x", maxFormatOutputChars+100)
	got := truncateTail(long, maxFormatOutputChars)
	if len(got) != maxFormatOutputChars+3 || !strings.HasPrefix(got, "...") {
		t.Errorf("expected truncated tail of %d chars with ellipsis prefix, got %d chars", maxFormatOutputChars, len(got))
	}
}
