package gates

import (
	"context"
	"os/exec"
	"slices"
	"strings"
	"testing"
)

func TestUnitTestGate_Run(t *testing.T) {
	oldExec := ExecCommand
	defer func() { ExecCommand = oldExec }()
	ExecCommand = mockExecCommand

	g := &UnitTestGate{}

	// 1. Tests PASS
	t.Setenv("MOCK_FAIL", "0")
	res := g.Run()
	if res.Status != "PASS" {
		t.Errorf("expected unit tests PASS, got: %s (%s)", res.Status, res.Message)
	}

	// 2. Tests FAIL (mock exits non-zero with no output)
	t.Setenv("MOCK_FAIL", "1")
	res = g.Run()
	if res.Status != "FAIL" {
		t.Errorf("expected unit tests FAIL, got: %s (%s)", res.Status, res.Message)
	}

	// 3. Tests FAIL with output: the message must contain a snippet of the failure output
	ExecCommand = func(command string, args ...string) *exec.Cmd {
		return exec.CommandContext(context.Background(), "sh", "-c", "echo '--- FAIL: TestUser_Create (0.00s)'; exit 1")
	}
	res = g.Run()
	if res.Status != "FAIL" {
		t.Errorf("expected unit tests FAIL, got: %s (%s)", res.Status, res.Message)
	}
	if !strings.Contains(res.Message, "--- FAIL: TestUser_Create") {
		t.Errorf("expected failure output snippet in message, got: %s", res.Message)
	}

	// 4. Invoked args must include -timeout=5m after -race
	var gotArgs []string
	ExecCommand = func(command string, args ...string) *exec.Cmd {
		gotArgs = append([]string{}, args...)
		return exec.CommandContext(context.Background(), "sh", "-c", "exit 0")
	}
	res = g.Run()
	if res.Status != "PASS" {
		t.Errorf("expected unit tests PASS, got: %s (%s)", res.Status, res.Message)
	}
	if !slices.Contains(gotArgs, "-timeout=5m") {
		t.Errorf("expected '-timeout=5m' in go test args, got: %v", gotArgs)
	}
	if len(gotArgs) < 2 || gotArgs[0] != "test" || gotArgs[1] != "-race" {
		t.Errorf("expected args to start with ['test', '-race'], got: %v", gotArgs)
	}
}

func TestTailSnippet(t *testing.T) {
	if got := tailSnippet([]byte("  \n")); got != "(no output)" {
		t.Errorf("expected '(no output)' for empty output, got: %q", got)
	}

	short := "--- FAIL: TestX"
	if got := tailSnippet([]byte(short)); got != short {
		t.Errorf("expected short output unchanged, got: %q", got)
	}

	long := make([]byte, 0, maxUnitTestSnippet+10)
	for i := 0; i < maxUnitTestSnippet+10; i++ {
		long = append(long, 'a')
	}
	got := tailSnippet(long)
	if len(got) != len("...")+maxUnitTestSnippet {
		t.Errorf("expected snippet capped at %d chars + ellipsis, got %d", maxUnitTestSnippet, len(got))
	}
	if !strings.HasPrefix(got, "...") {
		t.Errorf("expected capped snippet to start with '...', got: %q", got[:10])
	}
}
