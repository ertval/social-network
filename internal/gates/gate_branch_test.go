package gates

import (
	"strings"
	"testing"
)

func TestBranchGate_Run(t *testing.T) {
	oldExec := ExecCommand
	defer func() { ExecCommand = oldExec }()
	ExecCommand = mockGitExec

	t.Run("on main branch", func(t *testing.T) {
		t.Setenv("MOCK_SYM_BRANCH", "main")
		g := &BranchGate{}
		res := g.Run()
		if res.Status != "PASS" || !strings.Contains(res.Message, "on main") {
			t.Errorf("expected PASS for main branch, got: %s (%s)", res.Status, res.Message)
		}
	})

	t.Run("conventional branch and commit", func(t *testing.T) {
		// Mock defaults: branch ekaramet/S1-BE-05-db-factory, commit
		// feat(user): add auth handler — both valid.
		g := &BranchGate{}
		res := g.Run()
		if res.Status != "PASS" {
			t.Errorf("expected branch check PASS, got: %s (%s)", res.Status, res.Message)
		}
	})

	t.Run("current remediation branch and sprint commit", func(t *testing.T) {
		t.Setenv("MOCK_SYM_BRANCH", "ekaramet/S6-SD-35-gates-strict-audit-remediation")
		t.Setenv("MOCK_LOG_SUBJECTS", "docs(sprint): add S6-SD-35 review gates strict audit remediation ticket")
		g := &BranchGate{}
		res := g.Run()
		if res.Status != "PASS" {
			t.Errorf("expected PASS for current branch and docs(sprint) commit, got: %s (%s)", res.Status, res.Message)
		}
	})

	t.Run("taste scope commit", func(t *testing.T) {
		t.Setenv("MOCK_SYM_BRANCH", "ekaramet/S6-SD-35-gates-strict-audit-remediation")
		t.Setenv("MOCK_LOG_SUBJECTS", "fix(taste): enhance multi-agent environment handling and validation processes in taste profile")
		g := &BranchGate{}
		res := g.Run()
		if res.Status != "PASS" {
			t.Errorf("expected PASS for fix(taste) commit, got: %s (%s)", res.Status, res.Message)
		}
	})

	t.Run("non-conventional commit", func(t *testing.T) {
		t.Setenv("MOCK_COMMIT_FAIL", "1")
		g := &BranchGate{}
		res := g.Run()
		if res.Status != "FAIL" || !strings.Contains(res.Message, "non-conventional commit: 'Fixing code'") {
			t.Errorf("expected branch check FAIL for bad commit, got: %s (%s)", res.Status, res.Message)
		}
	})

	t.Run("unapproved branch username", func(t *testing.T) {
		t.Setenv("MOCK_SYM_BRANCH", "unapproved/S1-BE-01-add-auth")
		g := &BranchGate{}
		res := g.Run()
		if res.Status != "FAIL" || !strings.Contains(res.Message, "doesn't match '<username>") {
			t.Errorf("expected branch check FAIL for unapproved username, got: %s (%s)", res.Status, res.Message)
		}
	})

	t.Run("ticket-less branch detail", func(t *testing.T) {
		t.Setenv("MOCK_SYM_BRANCH", "ekaramet/foo-bar")
		g := &BranchGate{}
		res := g.Run()
		if res.Status != "FAIL" || !strings.Contains(res.Message, "doesn't match '<username>") {
			t.Errorf("expected branch check FAIL for ticket-less branch, got: %s (%s)", res.Status, res.Message)
		}
	})

	t.Run("git log error fails the gate", func(t *testing.T) {
		t.Setenv("MOCK_LOG_FAIL", "1")
		g := &BranchGate{}
		res := g.Run()
		if res.Status != "FAIL" || !strings.Contains(res.Message, "could not read commits") {
			t.Errorf("expected FAIL on git log error, got: %s (%s)", res.Status, res.Message)
		}
	})

	t.Run("detached HEAD is not an early pass", func(t *testing.T) {
		t.Setenv("MOCK_SYM_FAIL", "1")
		g := &BranchGate{}
		res := g.Run()
		if res.Status != "FAIL" || !strings.Contains(res.Message, "detached HEAD: cannot validate branch") {
			t.Errorf("expected FAIL for detached HEAD, got: %s (%s)", res.Status, res.Message)
		}
	})

	t.Run("detached HEAD still validates commits", func(t *testing.T) {
		t.Setenv("MOCK_SYM_FAIL", "1")
		t.Setenv("MOCK_COMMIT_FAIL", "1")
		g := &BranchGate{}
		res := g.Run()
		if res.Status != "FAIL" ||
			!strings.Contains(res.Message, "detached HEAD: cannot validate branch") ||
			!strings.Contains(res.Message, "non-conventional commit: 'Fixing code'") {
			t.Errorf("expected detached HEAD FAIL plus commit violation, got: %s (%s)", res.Status, res.Message)
		}
	})
}

func TestBranchGate_HistoricalAllowList(t *testing.T) {
	oldExec := ExecCommand
	defer func() { ExecCommand = oldExec }()
	ExecCommand = mockGitExec

	t.Run("allowlisted historical subject passes", func(t *testing.T) {
		t.Setenv("MOCK_LOG_SUBJECTS", "Add architecture visualizations for social network runtime|feat(user): add auth handler")
		g := &BranchGate{}
		res := g.Run()
		if res.Status != "PASS" {
			t.Errorf("expected PASS for allowlisted historical subject, got: %s (%s)", res.Status, res.Message)
		}
	})

	t.Run("same style subject not in allowlist fails", func(t *testing.T) {
		t.Setenv("MOCK_LOG_SUBJECTS", "Update README with new instructions")
		g := &BranchGate{}
		res := g.Run()
		if res.Status != "FAIL" || !strings.Contains(res.Message, "non-conventional commit: 'Update README with new instructions'") {
			t.Errorf("expected FAIL for non-allowlisted historical subject, got: %s (%s)", res.Status, res.Message)
		}
	})

	t.Run("merge commits are skipped", func(t *testing.T) {
		t.Setenv("MOCK_LOG_SUBJECTS", "Merge commit abc1234 into ekaramet/S1-BE-05-db-factory")
		g := &BranchGate{}
		res := g.Run()
		if res.Status != "PASS" {
			t.Errorf("expected PASS with only merge commits, got: %s (%s)", res.Status, res.Message)
		}
	})

	t.Run("allowlist entries are exact matches", func(t *testing.T) {
		// A suffix/prefix variation of an allowlisted subject must not pass.
		t.Setenv("MOCK_LOG_SUBJECTS", "Add architecture visualizations for social network runtime NOW")
		g := &BranchGate{}
		res := g.Run()
		if res.Status != "FAIL" {
			t.Errorf("expected FAIL for modified allowlisted subject, got: %s (%s)", res.Status, res.Message)
		}
	})
}

func TestBranchGate_BranchPattern(t *testing.T) {
	tests := []struct {
		branch string
		match  bool
	}{
		// accepted: ticket ID + kebab detail
		{"ekaramet/S6-SD-35-gates-strict-audit-remediation", true},
		{"epapamic/S1-BE-05-db-factory", true},
		{"dkotsi/42-fix-thing", true},
		{"geoikonomou/S0-SD-02-sd-qa-audit", true},
		{"smichail/7-ab", true},
		// rejected: ticket-less details
		{"ekaramet/foo-bar", false},
		{"ekaramet/fix-stuff", false},
		{"ekaramet/x-y", false},
		// rejected: missing detail
		{"ekaramet/S1-BE-05", false},
		{"ekaramet/S6-SD-35", false},
		{"dkotsi/42", false},
		// rejected: ticket prefix/suffix case
		{"ekaramet/S6-sd-35-gates", false},
		{"ekaramet/s6-SD-35-gates", false},
		// rejected: detail too short or not lowercase kebab
		{"ekaramet/S1-BE-05-x", false},
		{"ekaramet/S1-BE-05-Feature", false},
		// rejected: unknown user
		{"nobody/S1-BE-05-db-factory", false},
	}

	for _, tc := range tests {
		t.Run(tc.branch, func(t *testing.T) {
			if got := branchPattern.MatchString(tc.branch); got != tc.match {
				t.Errorf("branchPattern.MatchString(%q) = %v, want %v", tc.branch, got, tc.match)
			}
		})
	}
}

func TestBranchGate_CommitPattern(t *testing.T) {
	tests := []struct {
		msg   string
		match bool
	}{
		{"feat(user): add auth handler", true},
		{"fix(docs): resolve drift-report issues", true},
		{"refactor: migrate agent configurations", true},
		{"chore: hide all subagents except flowmaster", true},
		{"docs: replace all Biome references", true},
		{"feat!: breaking change", true},
		{"feat(user)!: breaking change with scope", true},
		{"feat(gates): add source file line limit checks to lint gate", true},
		{"docs(sprint): add S6-SD-35 review gates strict audit remediation ticket", true},
		{"feat(qa-orchestrator): add sd-qa-orchestrator workflow for automated ticket execution", true},
		{"fix(notifications): bypass Next.js proxy for SSE in Docker", true},
		{"invalid: commit msg", false},
		{"feat(invalid_scope): msg", false},
		{"docs(sprintx): unknown scope", false},
		{"Fixing code", false},
		{"Add random feature", false},
		{"Update README", false},
		{"Remove deprecated skills", false},
	}

	for _, tc := range tests {
		t.Run(tc.msg, func(t *testing.T) {
			matched := commitPattern.MatchString(tc.msg)
			if matched != tc.match {
				t.Errorf("expected match=%v for %q, got %v", tc.match, tc.msg, matched)
			}
		})
	}
}
