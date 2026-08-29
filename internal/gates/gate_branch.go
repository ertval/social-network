/*
BranchGate validates the current Git branch name against the strict pattern
'<username>/<ticket-ID>-<kebab-detail>' (a ticket ID is required) and checks
that all commit messages on the branch follow the Conventional Commits format,
with an explicit allowlist pinning the known non-conventional subjects already
present on main..HEAD.
*/

package gates

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// BranchGate validates branch naming and conventional commits (Gate #9).
type BranchGate struct{}

func (g *BranchGate) Name() string { return "branch" }

// historicalAllowList pins the exact non-conventional commit subjects that
// already exist on main..HEAD, so the gate stays green today while remaining
// strict for anything new. Entries are exact subject matches; conventional
// subjects must never be added here.
//
// TODO(S6-SD-35): rewrite history / squash on merge so these entries (and the
// allowlist itself) can be removed.
var historicalAllowList = []string{
	"fix(tests): update settings.json to include vitest commands and enhance testing capabilities", // TODO(S6-SD-35): rewrite history / squash on merge
	"Add architecture visualizations for social network runtime",                                   // TODO(S6-SD-35): rewrite history / squash on merge
	"Refactor code structure for improved readability and maintainability",                         // TODO(S6-SD-35): rewrite history / squash on merge
	"Remove deprecated skills and scripts related to caveman and RTK functionalities",              // TODO(S6-SD-35): rewrite history / squash on merge
	"Refactor gates package tests and DAG validation logic",                                        // TODO(S6-SD-35): rewrite history / squash on merge
}

var (
	// branchPattern requires '<username>/<ticket-ID>-<kebab-detail>': the
	// ticket is either a sprint ticket (S<n>-<PREFIX>-<n>) or a plain issue
	// number, and the detail is lowercase kebab-case with at least 2
	// characters. Ticket-less branches (e.g. ekaramet/foo-bar) are rejected.
	branchPattern = regexp.MustCompile(`^(epapamic|ekaramet|dkotsi|geoikonomou|smichail)/(S[0-9]+-[A-Z]+-[0-9]+|[0-9]+)-[a-z0-9-]{2,}$`)
	// commitPattern matches Conventional Commits subjects with an allowlisted
	// type and scope. 'sprint', 'qa-orchestrator', and 'taste' are scopes
	// used by repository development workflows and tooling.
	commitPattern = regexp.MustCompile(`^(feat|fix|test|refactor|chore|docs|style|perf|ci|build|revert|delete)(?:\((user|topic|follow|group|event|chat|oauth|core|platform|comment|docs|dev|gates|notification|notifications|settings|audit|skills|grill-me|lint|tracker|ticket-tracker|sprint|qa-orchestrator|taste)\))?!?:`)
)

func (g *BranchGate) Run() Result {
	what := "git branch name conformity and conventional commits history on the active branch"
	why := "to associate developer changes with ticket IDs (e.g. ekaramet/S1-BE-05-db-factory) and ensure clean structured commits"

	var errors []string

	// Use symbolic-ref: rev-parse --abbrev-ref prints a literal "HEAD" on a
	// detached checkout (e.g. CI), which previously early-passed the gate.
	branch, branchErr := GitSymbolicRefBranch()
	if branchErr != nil {
		// Detached HEAD: the branch name cannot be validated, but the commit
		// history still can (git log works detached) — do not early-pass.
		errors = append(errors, fmt.Sprintf("detached HEAD: cannot validate branch (%v)", branchErr))
	} else {
		if branch == "main" {
			return Result{
				Gate:    g.Name(),
				Status:  "PASS",
				Message: fmt.Sprintf("checked: %s | why: %s | status: OK - on main", what, why),
			}
		}
		if !branchPattern.MatchString(branch) {
			errors = append(errors, fmt.Sprintf("branch '%s' doesn't match '<username>/<ticket-ID>-<detail>'", branch))
		}
	}

	base := FindBaseBranch()
	commits, logErr := GitLog(base)
	if logErr != nil {
		errors = append(errors, fmt.Sprintf("could not read commits from base '%s': %v", base, logErr))
	} else {
		for _, msg := range commits {
			if strings.HasPrefix(msg, "Merge ") {
				continue // skip auto-generated merge commits
			}
			if commitPattern.MatchString(msg) {
				continue
			}
			if slices.Contains(historicalAllowList, msg) {
				continue // pinned historical exception; see historicalAllowList
			}
			errors = append(errors, fmt.Sprintf("non-conventional commit: '%s'", msg))
		}
	}

	if len(errors) > 0 {
		return Result{
			Gate:    g.Name(),
			Status:  "FAIL",
			Message: fmt.Sprintf("checked: %s | why: %s | status: FAIL - %s | debug: rename branch using 'git branch -m <new-name>' and fix commit history using 'git commit --amend' or interactive rebase", what, why, strings.Join(errors, "; ")),
		}
	}
	return Result{
		Gate:    g.Name(),
		Status:  "PASS",
		Message: fmt.Sprintf("checked: %s | why: %s | status: OK - branch name matches '<username>/<ticket-ID>-<detail>' and commit messages follow Conventional Commits", what, why),
	}
}
