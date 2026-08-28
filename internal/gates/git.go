/*
Git provides shared helper functions for Git repository interaction,
including retrieving the current branch name, finding the merge base,
fetching the commit log, and identifying changed files.
*/

package gates

import (
	"strings"
)

// FindBaseBranch resolves the correct base commit for comparison.
// Prefers the merge-base of main and HEAD — the actual fork point — over the
// moving main tip, which silently absorbs commits pushed by others and makes
// the diff baseline stale. Falls back to origin/main for CI/Gitea
// environments without a local main branch; a missing fallback is surfaced by
// callers through the error of the git command that consumes the base
// (e.g. GitLog in BranchGate).
func FindBaseBranch() string {
	cmd := ExecCommand("git", "merge-base", "main", "HEAD")
	out, err := cmd.Output()
	if err == nil {
		if base := strings.TrimSpace(string(out)); base != "" {
			return base
		}
	}
	return "origin/main"
}

// GitLog returns commit subjects between base..HEAD.
func GitLog(base string) ([]string, error) {
	// #nosec G204
	cmd := ExecCommand("git", "log", base+"..HEAD", "--format=%s")
	out, err := cmd.Output()
	if err != nil {
		return nil, err
	}
	raw := strings.TrimSpace(string(out))
	if raw == "" {
		return nil, nil
	}
	return strings.Split(raw, "\n"), nil
}

// GitBranch returns the current branch name.
//
// NOTE: on a detached HEAD git prints the literal string "HEAD" (not an
// error), so this helper cannot distinguish a detached checkout from a real
// branch. Gates that must validate the branch name use GitSymbolicRefBranch
// instead; this helper is kept as-is for callers that only need the early
// "on main or detached HEAD" behavior.
func GitBranch() string {
	cmd := ExecCommand("git", "rev-parse", "--abbrev-ref", "HEAD")
	out, err := cmd.Output()
	if err != nil {
		return "unknown"
	}
	return strings.TrimSpace(string(out))
}

// GitSymbolicRefBranch returns the current branch name via git symbolic-ref.
// Unlike GitBranch (rev-parse --abbrev-ref), it returns a non-nil error on a
// detached HEAD instead of the literal string "HEAD", so callers can detect a
// detached checkout and avoid silently skipping branch validation.
func GitSymbolicRefBranch() (string, error) {
	cmd := ExecCommand("git", "symbolic-ref", "--short", "HEAD")
	out, err := cmd.Output()
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}

// GitRepoRoot returns the absolute path to the root of the git repository.
func GitRepoRoot() string {
	cmd := ExecCommand("git", "rev-parse", "--show-toplevel")
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

// GitDiffFiles returns filenames changed between base..HEAD.
func GitDiffFiles(base string) ([]string, error) {
	// #nosec G204
	cmd := ExecCommand("git", "diff", base+"..HEAD", "--name-only")
	out, err := cmd.Output()
	if err != nil {
		return nil, err
	}
	raw := strings.TrimSpace(string(out))
	if raw == "" {
		return nil, nil
	}
	return strings.Split(raw, "\n"), nil
}
