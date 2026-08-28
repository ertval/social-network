package gates

import (
	"context"
	"os/exec"
	"strings"
	"testing"
)

func TestScopeDriftGate_Run(t *testing.T) {
	oldExec := ExecCommand
	defer func() { ExecCommand = oldExec }()
	ExecCommand = mockExecCommand

	t.Run("on main is informational SKIP", func(t *testing.T) {
		t.Setenv("MOCK_REV_MAIN", "1")
		g := &ScopeDriftGate{}
		res := g.Run()
		if res.Status != "SKIP" {
			t.Errorf("expected scope-drift SKIP on main (informational gate), got: %s", res.Status)
		}
		if !strings.Contains(res.Message, "not applicable on main") {
			t.Errorf("expected main-branch informational message, got: %s", res.Message)
		}
	})

	t.Run("on branch reports file count as SKIP", func(t *testing.T) {
		t.Setenv("MOCK_REV_MAIN", "0")
		g := &ScopeDriftGate{}
		res := g.Run()
		if res.Status != "SKIP" {
			t.Errorf("expected scope-drift SKIP on branch (informational gate), got: %s", res.Status)
		}
		// The mock diff yields exactly one file; the message must carry the count.
		if !strings.Contains(res.Message, "1 files changed") {
			t.Errorf("expected file count in message, got: %s", res.Message)
		}
		if !strings.Contains(res.Message, "vs abcdef123456") || !strings.Contains(res.Message, "review for unrelated changes") {
			t.Errorf("expected base and advisory wording in message, got: %s", res.Message)
		}
	})

	t.Run("on detached HEAD is SKIP", func(t *testing.T) {
		t.Setenv("MOCK_REV_MAIN", "0")
		ExecCommand = mockDetachedHeadExec
		defer func() { ExecCommand = mockExecCommand }()
		g := &ScopeDriftGate{}
		res := g.Run()
		if res.Status != "SKIP" {
			t.Errorf("expected scope-drift SKIP on detached HEAD, got: %s", res.Status)
		}
		if !strings.Contains(res.Message, "detached HEAD") {
			t.Errorf("expected detached HEAD informational message, got: %s", res.Message)
		}
	})

	t.Run("with no changes is SKIP", func(t *testing.T) {
		t.Setenv("MOCK_REV_MAIN", "0")
		t.Setenv("MOCK_GIT_EMPTY", "1")
		defer func() { t.Setenv("MOCK_GIT_EMPTY", "0") }()
		g := &ScopeDriftGate{}
		res := g.Run()
		if res.Status != "SKIP" {
			t.Errorf("expected scope-drift SKIP with no changes, got: %s", res.Status)
		}
		if !strings.Contains(res.Message, "no changes from abcdef123456") {
			t.Errorf("expected 'no changes from <base>' message, got: %s", res.Message)
		}
	})
}

func TestScopeDriftGate_Error(t *testing.T) {
	oldExec := ExecCommand
	defer func() { ExecCommand = oldExec }()
	ExecCommand = mockExecCommand

	g := &ScopeDriftGate{}
	t.Setenv("MOCK_FAIL", "1")
	res := g.Run()
	if res.Status != "SKIP" {
		t.Errorf("expected SKIP on git error, got: %s", res.Status)
	}
	// Git errors must surface as "could not diff", never masked as "no changes".
	if !strings.Contains(res.Message, "could not diff") {
		t.Errorf("expected 'could not diff' message on git error, got: %s", res.Message)
	}
	if strings.Contains(res.Message, "no changes") {
		t.Errorf("git error must not be masked as 'no changes', got: %s", res.Message)
	}
}

// mockDetachedHeadExec mocks a repository in a detached-HEAD state:
// `git rev-parse --abbrev-ref HEAD` prints the literal "HEAD".
func mockDetachedHeadExec(command string, args ...string) *exec.Cmd {
	script := "exit 0"
	if command == "git" && len(args) > 1 && args[0] == "rev-parse" && args[1] == "--abbrev-ref" {
		script = "echo 'HEAD'"
	}
	return exec.CommandContext(context.Background(), "sh", "-c", script)
}
