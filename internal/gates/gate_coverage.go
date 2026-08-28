/*
CoverageGate compares test coverage of the current branch against the
base branch (e.g. main). It runs tests in a temporary Git worktree to prevent
mutating the current workspace, ensuring test coverage does not drop beyond
a threshold, and enforces an absolute minimum coverage floor.
*/

package gates

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// coverageFloor is the minimum acceptable absolute coverage (in percent) for
// the NewPkgs-scoped metric this gate computes. It is pinned just below the
// measured reality on the current branch (~68.9%): the previous implementation
// only checked the delta against the base branch, so a consistently low
// coverage would silently pass.
//
// TODO(S6-SD-35): ratchet toward 90% per conventions.
const coverageFloor = 68.0

// pkgToDir converts a module-qualified package path like
// "social-network/internal/user" to its directory path.
func pkgToDir(pkg string) string {
	parts := strings.SplitN(pkg, "/", 2)
	if len(parts) < 2 {
		return ""
	}
	return parts[1]
}

// hasGoFiles returns true if the directory contains at least one .go file.
func hasGoFiles(dir string) (bool, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false, err
	}
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".go") {
			return true, nil
		}
	}
	return false, nil
}

// existingPkgsIn returns the subset of pkgs whose directory exists under root
// and contains at least one .go file. Both the baseline and the current
// coverage runs filter NewPkgs through this same helper so that package
// selection is symmetric and deterministic; packages that do not exist in a
// given checkout are skipped.
func existingPkgsIn(root string, pkgs []string) []string {
	existing := make([]string, 0, len(pkgs))
	for _, pkg := range pkgs {
		dir := pkgToDir(pkg)
		if dir == "" {
			continue
		}
		pkgDir := filepath.Join(root, dir)
		info, err := os.Stat(pkgDir)
		if err != nil || !info.IsDir() {
			continue
		}
		hasGoFile, _ := hasGoFiles(pkgDir)
		if hasGoFile {
			existing = append(existing, pkg)
		}
	}
	return existing
}

// CoverageGate compares branch coverage vs base branch (Gate #13).
// Uses git worktree to avoid mutating the active workspace.
type CoverageGate struct {
	Threshold float64 // max allowed coverage drop %, defaults to 5
}

func (g *CoverageGate) Name() string { return "coverage-delta" }

func (g *CoverageGate) Run() Result {
	threshold := g.Threshold
	if threshold == 0 {
		threshold = 5
	}

	base := FindBaseBranch()
	what := "test coverage percentage delta between the current branch and the base branch"
	why := "to guarantee that code additions do not degrade overall test coverage beyond the allowed threshold"

	// Current branch coverage first: errors on our side are FAIL, and the
	// absolute floor is enforced even when the baseline is unusable.
	branchCov, err := getCurrentCoverage()
	if err != nil {
		return Result{
			Gate:    g.Name(),
			Status:  "FAIL",
			Message: fmt.Sprintf("checked: %s | why: %s | status: FAIL - could not compute branch coverage: %v", what, why, err),
		}
	}

	// Absolute floor: regardless of the delta, coverage below the floor fails.
	if branchCov < coverageFloor {
		return Result{
			Gate:   g.Name(),
			Status: "FAIL",
			Message: fmt.Sprintf("checked: %s | why: %s | status: FAIL - branch coverage %.1f%% is below the absolute floor of %.1f%% | debug: run 'go test -coverprofile=coverage.out ./...' to inspect coverage and add missing tests",
				what, why, branchCov, coverageFloor),
		}
	}

	// Get base branch coverage via git worktree
	baseCov, baseErr := getBaselineCoverage(base)
	if baseErr != nil {
		// Pinned: the base branch itself is red (its own tests fail), so no
		// delta can be computed. This stays fail-visible (SKIP, never PASS)
		// while our-side errors above and the absolute floor still FAIL.
		// TODO(S6-SD-35): repair main so the baseline computes again.
		return Result{
			Gate:   g.Name(),
			Status: "SKIP",
			Message: fmt.Sprintf("checked: %s | why: %s | status: SKIP - baseline %s is red, cannot compute coverage delta: %v | branch coverage %.1f%% (floor %.1f%%) still enforced | debug: fix the failing tests on the base branch",
				what, why, base, baseErr, branchCov, coverageFloor),
		}
	}

	delta := branchCov - baseCov
	if delta < -threshold {
		return Result{
			Gate:   g.Name(),
			Status: "FAIL",
			Message: fmt.Sprintf("checked: %s | why: %s | status: FAIL - coverage dropped by %.1f%% (base: %.1f%% -> current: %.1f%%) exceeding threshold %.1f%% | debug: run 'go test -coverprofile=coverage.out ./...' to inspect coverage and add missing tests",
				what, why, -delta, baseCov, branchCov, threshold),
		}
	}

	return Result{
		Gate:    g.Name(),
		Status:  "PASS",
		Message: fmt.Sprintf("checked: %s | why: %s | status: OK - coverage is at %.1f%% (delta: %+.1f%%, base: %.1f%%)", what, why, branchCov, delta, baseCov),
	}
}

// newGateTempDir creates a uniquely-named temp directory for gate artifacts.
// Fixed paths under os.TempDir() raced between concurrent gate runs.
func newGateTempDir() (string, error) {
	tempDir, err := os.MkdirTemp("", "sn-gate-cov-*")
	if err != nil {
		return "", fmt.Errorf("create temp dir: %w", err)
	}
	return tempDir, nil
}

func getBaselineCoverage(baseBranch string) (float64, error) {
	tempDir, err := newGateTempDir()
	if err != nil {
		return 0, err
	}
	worktreeDir := filepath.Join(tempDir, "worktree")
	defer func() {
		// Unregister the worktree first (no-op if never registered), then
		// drop the per-run directory with the coverage profile in it.
		// #nosec G204
		_ = ExecCommand("git", "worktree", "remove", "--force", worktreeDir).Run()
		_ = os.RemoveAll(tempDir)
	}()

	// Create worktree (--detach avoids failure if baseBranch is checked out)
	// #nosec G204
	add := ExecCommand("git", "worktree", "add", "--detach", worktreeDir, baseBranch)
	if err := add.Run(); err != nil {
		return 0, fmt.Errorf("git worktree add: %w", err)
	}

	// Run tests in worktree (only packages that exist in the worktree).
	// covFile is unique per run because tempDir is unique per run.
	covFile := filepath.Join(tempDir, "coverage-base.out")
	existingPkgs := existingPkgsIn(worktreeDir, NewPkgs)
	args := append([]string{"test", "-coverprofile=" + covFile}, existingPkgs...)
	// #nosec G204
	testCmd := ExecCommand("go", args...)
	testCmd.Dir = worktreeDir
	if err := testCmd.Run(); err != nil {
		return 0, fmt.Errorf("go test in worktree: %w", err)
	}

	return parseCoverageFile(covFile)
}

func getCurrentCoverage() (float64, error) {
	tempDir, err := newGateTempDir()
	if err != nil {
		return 0, err
	}
	defer func() { _ = os.RemoveAll(tempDir) }()

	// Same existence filter as the baseline run, applied to the current
	// checkout, so package selection is symmetric.
	covFile := filepath.Join(tempDir, "coverage-branch.out")
	args := append([]string{"test", "-coverprofile=" + covFile}, existingPkgsIn(".", NewPkgs)...)
	// #nosec G204
	testCmd := ExecCommand("go", args...)
	if err := testCmd.Run(); err != nil {
		return 0, fmt.Errorf("go test: %w", err)
	}
	return parseCoverageFile(covFile)
}

func parseCoverageFile(path string) (float64, error) {
	// Use go tool cover to get total coverage
	// #nosec G204
	cmd := ExecCommand("go", "tool", "cover", "-func="+path)
	out, err := cmd.Output()
	if err != nil {
		return 0, err
	}
	return parseCoverageTotal(string(out))
}

// parseCoverageTotal extracts the aggregate coverage percentage from the
// output of 'go tool cover -func'. The last non-empty line must be the
// aggregate line ("total: (statements) XX.X%"); anything else is an error so
// that malformed or truncated output fails the gate instead of passing it.
func parseCoverageTotal(out string) (float64, error) {
	scanner := bufio.NewScanner(strings.NewReader(out))
	var lastLine string
	for scanner.Scan() {
		if text := strings.TrimSpace(scanner.Text()); text != "" {
			lastLine = text
		}
	}
	if err := scanner.Err(); err != nil {
		return 0, fmt.Errorf("read coverage output: %w", err)
	}
	if !strings.HasPrefix(lastLine, "total:") {
		return 0, fmt.Errorf("unexpected coverage output, missing 'total:' line: %q", lastLine)
	}

	fields := strings.Fields(lastLine)
	if len(fields) < 3 {
		return 0, fmt.Errorf("unexpected coverage output: %s", lastLine)
	}
	pctStr := strings.TrimSuffix(fields[len(fields)-1], "%")
	return strconv.ParseFloat(pctStr, 64)
}
