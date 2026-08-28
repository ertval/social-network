package gates

import (
	"context"
	"os"
	"os/exec"
	"strings"
	"testing"
)

// mockGitExec is a git-focused ExecCommand mock for the branch-gate and
// git-helper tests. It is intentionally defined here (instead of extending
// mockExecCommand in helper_test.go) so these tests can control symbolic-ref,
// merge-base and log output independently via environment variables without
// touching the fixtures of other gates.
//
//nolint:gocognit,gosec
func mockGitExec(command string, args ...string) *exec.Cmd {
	script := "exit 0"

	if command == "git" && len(args) > 0 {
		switch args[0] {
		case "symbolic-ref":
			switch {
			case os.Getenv("MOCK_SYM_FAIL") == "1":
				script = "exit 1"
			case os.Getenv("MOCK_SYM_BRANCH") != "":
				script = "echo '" + os.Getenv("MOCK_SYM_BRANCH") + "'"
			default:
				script = "echo 'ekaramet/S1-BE-05-db-factory'"
			}
		case "merge-base":
			if os.Getenv("MOCK_MERGE_FAIL") == "1" {
				script = "exit 1"
			} else {
				script = "echo 'abcdef123456'"
			}
		case "log":
			switch {
			case os.Getenv("MOCK_LOG_FAIL") == "1":
				script = "exit 1"
			case os.Getenv("MOCK_LOG_SUBJECTS") != "":
				parts := strings.Split(os.Getenv("MOCK_LOG_SUBJECTS"), "|")
				quoted := make([]string, len(parts))
				for i, p := range parts {
					quoted[i] = "'" + p + "'"
				}
				script = "printf '%s\\n' " + strings.Join(quoted, " ")
			case os.Getenv("MOCK_GIT_EMPTY") == "1":
				script = "echo ''"
			case os.Getenv("MOCK_COMMIT_FAIL") == "1":
				script = "echo 'Fixing code'"
			default:
				script = "echo 'feat(user): add auth handler'"
			}
		case "rev-parse":
			switch {
			case os.Getenv("MOCK_REV_FAIL") == "1":
				script = "exit 1"
			case len(args) > 1 && args[1] == "--show-toplevel":
				script = "echo '/mock/root'"
			default:
				script = "echo 'ekaramet/S1-BE-01-add-auth'"
			}
		case "diff":
			if os.Getenv("MOCK_GIT_EMPTY") == "1" {
				script = "echo ''"
			} else {
				script = "echo 'internal/user/user.go'"
			}
		}
	}

	return exec.CommandContext(context.Background(), "sh", "-c", script)
}

func TestGitHelpers(t *testing.T) {
	oldExec := ExecCommand
	defer func() { ExecCommand = oldExec }()
	ExecCommand = mockGitExec

	// FindBaseBranch prefers the merge-base commit (the actual fork point)
	// over the moving main tip.
	base := FindBaseBranch()
	if base != "abcdef123456" {
		t.Errorf("expected merge-base commit as base, got: %s", base)
	}

	// GitLog
	log, err := GitLog("main")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(log) != 1 || log[0] != "feat(user): add auth handler" {
		t.Errorf("unexpected git log: %v", log)
	}

	// GitBranch (rev-parse based; prints a literal branch name)
	branch := GitBranch()
	if branch != "ekaramet/S1-BE-01-add-auth" {
		t.Errorf("expected ekaramet/S1-BE-01-add-auth, got: %s", branch)
	}

	// GitSymbolicRefBranch (fails on detached HEAD instead of printing HEAD)
	symBranch, symErr := GitSymbolicRefBranch()
	if symErr != nil {
		t.Fatalf("unexpected symbolic-ref error: %v", symErr)
	}
	if symBranch != "ekaramet/S1-BE-05-db-factory" {
		t.Errorf("expected ekaramet/S1-BE-05-db-factory, got: %s", symBranch)
	}

	// GitDiffFiles
	files, err := GitDiffFiles("main")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(files) != 1 || files[0] != "internal/user/user.go" {
		t.Errorf("unexpected files: %v", files)
	}
}

func TestGitHelpers_Empty(t *testing.T) {
	oldExec := ExecCommand
	defer func() { ExecCommand = oldExec }()
	ExecCommand = mockGitExec

	t.Setenv("MOCK_GIT_EMPTY", "1")

	log, err := GitLog("main")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if log != nil {
		t.Errorf("expected nil log for empty output, got: %v", log)
	}

	files, err := GitDiffFiles("main")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if files != nil {
		t.Errorf("expected nil files for empty output, got: %v", files)
	}
}

func TestGitHelpers_RepoRoot(t *testing.T) {
	oldExec := ExecCommand
	defer func() { ExecCommand = oldExec }()
	ExecCommand = mockGitExec

	root := GitRepoRoot()
	if root != "/mock/root" {
		t.Errorf("expected /mock/root, got: %s", root)
	}
}

func TestGitHelpers_RepoRootFail(t *testing.T) {
	oldExec := ExecCommand
	defer func() { ExecCommand = oldExec }()
	ExecCommand = mockGitExec

	t.Setenv("MOCK_REV_FAIL", "1")
	root := GitRepoRoot()
	if root != "" {
		t.Errorf("expected empty string on failure, got: %s", root)
	}
}

func TestGitSymbolicRefBranch_Detached(t *testing.T) {
	oldExec := ExecCommand
	defer func() { ExecCommand = oldExec }()
	ExecCommand = mockGitExec

	t.Setenv("MOCK_SYM_FAIL", "1")

	branch, err := GitSymbolicRefBranch()
	if err == nil {
		t.Error("expected error for detached HEAD (symbolic-ref failure), got none")
	}
	if branch != "" {
		t.Errorf("expected empty branch name on detached HEAD, got: %s", branch)
	}
}

func TestGitSymbolicRefBranch_CustomBranch(t *testing.T) {
	oldExec := ExecCommand
	defer func() { ExecCommand = oldExec }()
	ExecCommand = mockGitExec

	t.Setenv("MOCK_SYM_BRANCH", "ekaramet/S6-SD-35-gates-strict-audit-remediation")

	branch, err := GitSymbolicRefBranch()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if branch != "ekaramet/S6-SD-35-gates-strict-audit-remediation" {
		t.Errorf("unexpected branch: %s", branch)
	}
}

func TestFindBaseBranch_FallbackOriginMain(t *testing.T) {
	oldExec := ExecCommand
	defer func() { ExecCommand = oldExec }()
	ExecCommand = mockGitExec

	// No local main (merge-base fails, e.g. CI clone) -> origin/main fallback.
	t.Setenv("MOCK_MERGE_FAIL", "1")

	base := FindBaseBranch()
	if base != "origin/main" {
		t.Errorf("expected origin/main fallback, got: %s", base)
	}
}
