package gates

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// fakeExecForCoverage returns an ExecCommand replacement that simulates a
// successful test run (touching the coverprofile) and serves the given canned
// `go tool cover -func` output lines in order for successive parse calls
// (current first, then baseline). The last entry repeats once exhausted.
// It mirrors the relevant parts of mockExecCommand but allows controlling the
// reported coverage percentage per call, which mockExecCommand cannot.
func fakeExecForCoverage(coverLines ...string) func(string, ...string) *exec.Cmd {
	calls := 0
	return func(command string, args ...string) *exec.Cmd {
		script := "exit 0"
		switch {
		case command == "git" && len(args) > 3 && args[1] == "add":
			// Simulate `git worktree add` by creating the worktree dir.
			script = fmt.Sprintf("mkdir -p %s; exit 0", args[3])
		case command == "go" && len(args) > 0 && args[0] == "test":
			for _, arg := range args {
				if covPath, ok := strings.CutPrefix(arg, "-coverprofile="); ok {
					script = fmt.Sprintf("touch %s; exit 0", covPath)
					break
				}
			}
		case command == "go" && len(args) > 1 && args[0] == "tool" && args[1] == "cover":
			idx := calls
			if idx >= len(coverLines) {
				idx = len(coverLines) - 1
			}
			calls++
			script = fmt.Sprintf("echo '%s'", coverLines[idx])
		}
		return exec.CommandContext(context.Background(), "sh", "-c", script)
	}
}

func TestCoverageGate_Run(t *testing.T) {
	oldExec := ExecCommand
	defer func() { ExecCommand = oldExec }()
	ExecCommand = mockExecCommand

	g := &CoverageGate{Threshold: 5}

	// Delta within limit and above the floor -> PASS.
	t.Setenv("MOCK_FAIL", "0")
	t.Setenv("MOCK_COVER_MALFORMED", "0")
	res := g.Run()
	if res.Status != "PASS" {
		t.Errorf("expected coverage PASS, got: %s (%s)", res.Status, res.Message)
	}
}

// TestCoverageGate_ErrorIsFail verifies the gate fails closed: any error while
// computing coverage (e.g. red tests, worktree failures) must produce a FAIL
// result, never a PASS.
func TestCoverageGate_ErrorIsFail(t *testing.T) {
	oldExec := ExecCommand
	defer func() { ExecCommand = oldExec }()
	ExecCommand = mockExecCommand

	t.Setenv("MOCK_FAIL", "1")
	res := (&CoverageGate{Threshold: 5}).Run()
	if res.Status != "FAIL" {
		t.Errorf("expected FAIL when coverage cannot be computed, got: %s (%s)", res.Status, res.Message)
	}
	if !strings.Contains(res.Message, "could not compute") {
		t.Errorf("expected FAIL message to name the computation failure, got: %s", res.Message)
	}
}

// TestCoverageGate_ParseErrorIsFail verifies unparseable coverage output fails
// the gate instead of passing it advisory-style.
func TestCoverageGate_ParseErrorIsFail(t *testing.T) {
	t.Run("baseline coverage output malformed", func(t *testing.T) {
		oldExec := ExecCommand
		defer func() { ExecCommand = oldExec }()
		ExecCommand = mockExecCommand

		t.Setenv("MOCK_FAIL", "0")
		t.Setenv("MOCK_COVER_MALFORMED", "1")
		res := (&CoverageGate{Threshold: 5}).Run()
		if res.Status != "FAIL" {
			t.Errorf("expected FAIL on malformed coverage output, got: %s (%s)", res.Status, res.Message)
		}
		if !strings.Contains(res.Message, "could not compute") {
			t.Errorf("expected FAIL message to name the computation failure, got: %s", res.Message)
		}
	})

	t.Run("current coverage output malformed", func(t *testing.T) {
		oldExec := ExecCommand
		defer func() { ExecCommand = oldExec }()
		ExecCommand = fakeExecForCoverage(
			"42.0%",                     // current output has no 'total:' line
			"total: (statements) 92.5%", // baseline parses fine
		)

		res := (&CoverageGate{Threshold: 5}).Run()
		if res.Status != "FAIL" {
			t.Errorf("expected FAIL on malformed current coverage output, got: %s (%s)", res.Status, res.Message)
		}
		if !strings.Contains(res.Message, "could not compute branch coverage") {
			t.Errorf("expected FAIL message to name the branch coverage failure, got: %s", res.Message)
		}
	})
}

// TestCoverageGate_BaselineRedIsSkip pins the reality that the base branch can
// be red: a baseline measurement failure yields a fail-visible SKIP (never a
// silent PASS) while the absolute floor on current coverage stays enforced.
func TestCoverageGate_BaselineRedIsSkip(t *testing.T) {
	oldExec := ExecCommand
	defer func() { ExecCommand = oldExec }()
	ExecCommand = fakeExecForCoverage(
		"total: (statements) 92.5%", // current parses fine
		"42.0%",                     // baseline output malformed (simulates red base)
	)

	res := (&CoverageGate{Threshold: 5}).Run()
	if res.Status != "SKIP" {
		t.Errorf("expected SKIP when the baseline is red, got: %s (%s)", res.Status, res.Message)
	}
	if !strings.Contains(res.Message, "baseline") || !strings.Contains(res.Message, "is red") {
		t.Errorf("expected SKIP message to name the red baseline, got: %s", res.Message)
	}
	if !strings.Contains(res.Message, "92.5%") {
		t.Errorf("expected SKIP message to still report branch coverage, got: %s", res.Message)
	}
	if strings.Contains(res.Message, "status: OK") {
		t.Errorf("red baseline must never yield a PASS, got: %s", res.Message)
	}
}

// TestCoverageGate_AbsoluteFloorFail verifies the absolute coverage floor:
// 50% coverage (well below the 68% floor) with a zero delta must FAIL even
// though the delta check alone would pass.
func TestCoverageGate_AbsoluteFloorFail(t *testing.T) {
	oldExec := ExecCommand
	defer func() { ExecCommand = oldExec }()
	ExecCommand = fakeExecForCoverage("total: (statements) 50.0%")

	res := (&CoverageGate{Threshold: 5}).Run()
	if res.Status != "FAIL" {
		t.Errorf("expected FAIL for coverage below the absolute floor, got: %s (%s)", res.Status, res.Message)
	}
	if !strings.Contains(res.Message, "50.0% is below the absolute floor of 68.0%") {
		t.Errorf("expected FAIL message to name the floor violation, got: %s", res.Message)
	}
}

// TestCoverageGate_AbsoluteFloorPass verifies coverage above the floor with a
// zero delta passes.
func TestCoverageGate_AbsoluteFloorPass(t *testing.T) {
	oldExec := ExecCommand
	defer func() { ExecCommand = oldExec }()
	ExecCommand = fakeExecForCoverage("total: (statements) 70.0%")

	res := (&CoverageGate{Threshold: 5}).Run()
	if res.Status != "PASS" {
		t.Errorf("expected PASS for coverage above the floor with zero delta, got: %s (%s)", res.Status, res.Message)
	}
	if !strings.Contains(res.Message, "coverage is at 70.0%") {
		t.Errorf("expected PASS message to report current coverage, got: %s", res.Message)
	}
}

// TestCoverageGate_DeltaFail verifies a coverage drop beyond the threshold is
// still reported, even when both values are above the absolute floor.
func TestCoverageGate_DeltaFail(t *testing.T) {
	oldExec := ExecCommand
	defer func() { ExecCommand = oldExec }()
	ExecCommand = fakeExecForCoverage(
		"total: (statements) 85.5%", // current: -7.0%
		"total: (statements) 92.5%", // base
	)

	res := (&CoverageGate{Threshold: 5}).Run()
	if res.Status != "FAIL" {
		t.Errorf("expected FAIL for coverage drop beyond threshold, got: %s (%s)", res.Status, res.Message)
	}
	if !strings.Contains(res.Message, "coverage dropped by 7.0%") {
		t.Errorf("expected FAIL message to report the drop, got: %s", res.Message)
	}
}

func TestCoverageGate_Errors(t *testing.T) {
	oldExec := ExecCommand
	defer func() { ExecCommand = oldExec }()
	ExecCommand = mockExecCommand

	t.Run("getCurrentCoverage command fail", func(t *testing.T) {
		t.Setenv("MOCK_FAIL", "1")
		_, err := getCurrentCoverage()
		if err == nil {
			t.Error("expected error for go test command failure, got none")
		}
	})

	t.Run("parseCoverageFile malformed cover", func(t *testing.T) {
		t.Setenv("MOCK_FAIL", "0")
		t.Setenv("MOCK_COVER_MALFORMED", "1")
		_, err := parseCoverageFile(filepath.Join(t.TempDir(), "coverage.out"))
		if err == nil {
			t.Error("expected error for malformed cover output, got none")
		}
	})

	t.Run("parseCoverageFile valid cover", func(t *testing.T) {
		t.Setenv("MOCK_FAIL", "0")
		t.Setenv("MOCK_COVER_MALFORMED", "0")
		got, err := parseCoverageFile(filepath.Join(t.TempDir(), "coverage.out"))
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if got != 92.5 {
			t.Errorf("parseCoverageFile() = %v, want 92.5", got)
		}
	})
}

// TestParseCoverageTotal covers the aggregate-line parser directly: it must
// require the last non-empty line to carry the 'total:' prefix and must fail
// on scanner errors.
func TestParseCoverageTotal(t *testing.T) {
	tests := []struct {
		name    string
		out     string
		want    float64
		wantErr bool
	}{
		{
			name: "valid total line after per-file lines",
			out: "mode: set\n" +
				"social-network/internal/user/user.go:12.13,14.2 1 0\n" +
				"total: (statements) 68.9%\n",
			want: 68.9,
		},
		{
			name:    "last line without total: prefix",
			out:     "mode: set\nuser.go:1.2,3.4 1 1\n",
			wantErr: true,
		},
		{
			name:    "empty output",
			out:     "",
			wantErr: true,
		},
		{
			name:    "blank lines only",
			out:     "\n\n",
			wantErr: true,
		},
		{
			name:    "total line without percentage",
			out:     "total: (statements)\n",
			wantErr: true,
		},
		{
			name:    "total line with non-numeric percentage",
			out:     "total: (statements) notanumber%\n",
			wantErr: true,
		},
		{
			name:    "line exceeding scanner buffer triggers scanner error",
			out:     strings.Repeat("a", 70000), // > bufio.MaxScanTokenSize
			wantErr: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseCoverageTotal(tt.out)
			if tt.wantErr {
				if err == nil {
					t.Errorf("parseCoverageTotal(%q) expected error, got %v", tt.out, got)
				}
				return
			}
			if err != nil {
				t.Fatalf("parseCoverageTotal(%q) unexpected error: %v", tt.out, err)
			}
			if got < tt.want-1e-9 || got > tt.want+1e-9 {
				t.Errorf("parseCoverageTotal(%q) = %v, want %v", tt.out, got, tt.want)
			}
		})
	}
}

// TestParseCoverageTotal_ScannerError verifies the scanner.Err() path
// surfaces as a wrapping error, not as a zero-coverage success.
func TestParseCoverageTotal_ScannerError(t *testing.T) {
	_, err := parseCoverageTotal(strings.Repeat("a", 70000))
	if err == nil {
		t.Fatal("expected scanner error for oversized line, got none")
	}
	if !errors.Is(err, bufio.ErrTooLong) {
		t.Errorf("expected bufio.ErrTooLong cause, got: %v", err)
	}
}

func TestHasGoFiles(t *testing.T) {
	dir := t.TempDir()

	// Dir with .go file → true
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte("package main\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	ok, err := hasGoFiles(dir)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !ok {
		t.Error("expected hasGoFiles to return true")
	}

	// Dir without .go files → false
	dir2 := t.TempDir()
	if wErr := os.WriteFile(filepath.Join(dir2, "readme.txt"), []byte("hello"), 0o600); wErr != nil {
		t.Fatal(wErr)
	}
	ok, err = hasGoFiles(dir2)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if ok {
		t.Error("expected hasGoFiles to return false")
	}

	// Non-existent dir → error
	_, err = hasGoFiles("/nonexistent-path-12345")
	if err == nil {
		t.Error("expected error for non-existent dir")
	}
}

func TestPkgToDir(t *testing.T) {
	tests := []struct {
		pkg  string
		want string
	}{
		{"social-network/internal/user", "internal/user"},
		{"social-network/cmd/gates", "cmd/gates"},
		{"no-slash", ""},
		{"", ""},
	}
	for _, tt := range tests {
		got := pkgToDir(tt.pkg)
		if got != tt.want {
			t.Errorf("pkgToDir(%q) = %q, want %q", tt.pkg, got, tt.want)
		}
	}
}
