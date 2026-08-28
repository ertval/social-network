/*
ScopeDriftGate reports the number of files changed between the current branch
and the base branch as an informational, advisory-only signal to monitor
unexpected scope drift during ticket implementation.

The gate is demoted to informational: every outcome is SKIP. It never returns
PASS (it does not verify anything) and never FAIL (it must never affect the
overall result or block the pipeline).
*/

package gates

import (
	"fmt"
	"strings"
)

// ScopeDriftGate reports scope drift — informational only (Gate #10).
// Every return path is SKIP: the diff count is surfaced for review, but the
// gate never claims verification (PASS) and never blocks (FAIL).
type ScopeDriftGate struct{}

func (g *ScopeDriftGate) Name() string { return "scope-drift" }

func (g *ScopeDriftGate) Run() Result {
	branch := GitBranch()
	what := "informational count and names of files changed between the current branch and the base branch (advisory only)"
	why := "to surface potential scope drift (unplanned changes) for review and encourage surgical edits; advisory only, never affects the overall result"

	// Not applicable on main: there is no ticket branch to diff against the base.
	if branch == "main" {
		return Result{
			Gate:    g.Name(),
			Status:  "SKIP",
			Message: fmt.Sprintf("checked: %s | why: %s | status: SKIP - informational gate not applicable on main (no ticket branch to diff)", what, why),
		}
	}

	// Detached HEAD: rev-parse prints the literal "HEAD", so there is no branch
	// context to compare. Still informational — never a failure.
	if branch == "HEAD" {
		return Result{
			Gate:    g.Name(),
			Status:  "SKIP",
			Message: fmt.Sprintf("checked: %s | why: %s | status: SKIP - informational gate skipped on detached HEAD (no branch context to diff)", what, why),
		}
	}

	base := FindBaseBranch()
	files, err := GitDiffFiles(base)
	if err != nil {
		// Git failures must not be masked as "no changes"; report the error and stay informational.
		return Result{
			Gate:    g.Name(),
			Status:  "SKIP",
			Message: fmt.Sprintf("checked: %s | why: %s | status: SKIP - could not diff: %v", what, why, err),
		}
	}

	if len(files) == 0 {
		return Result{
			Gate:    g.Name(),
			Status:  "SKIP",
			Message: fmt.Sprintf("checked: %s | why: %s | status: SKIP - informational: no changes from %s", what, why, base),
		}
	}

	// Advisory: report the file count and a sample of changed files; never PASS/FAIL.
	return Result{
		Gate:    g.Name(),
		Status:  "SKIP",
		Message: fmt.Sprintf("checked: %s | why: %s | status: SKIP - informational: %d files changed vs %s — review for unrelated changes: %s", what, why, len(files), base, strings.Join(files[:min(len(files), 5)], ", ")),
	}
}
