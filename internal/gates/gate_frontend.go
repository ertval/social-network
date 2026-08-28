/*
FrontendGate runs frontend lint, format, typecheck, and test checks.
It checks for the presence of frontend-next or frontend directories, and runs
the corresponding package manager (bun) commands.
*/

package gates

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// frontendSnippetLimit caps the output snippet included per failing step in
// the gate failure message, so a single report stays readable while still
// pointing at the actual error.
const frontendSnippetLimit = 500

// FrontendGate runs frontend CI scripts.
type FrontendGate struct{}

func (g *FrontendGate) Name() string { return "frontend" }

// frontendStep describes one package.json script executed by FrontendGate.
type frontendStep struct {
	name   string // display name used in failure reports
	script string // package.json script executed via 'bun run <script>'
}

// frontendSteps is the full CI step list. Every step must map to an existing
// script in the frontend package.json; the gate verifies this up front so a
// renamed or deleted script is reported explicitly instead of surfacing as a
// generic command failure.
var frontendSteps = []frontendStep{
	{name: "lint", script: "lint"},
	{name: "format:check", script: "format:check"},
	{name: "typecheck", script: "type-check"},
	{name: "test", script: "test"},
}

func (g *FrontendGate) Run() Result {
	root := GitRepoRoot()
	if root == "" {
		// TODO(S6-SD-35): GitRepoRoot() returns "" on error (git.go is owned by
		// another workstream); fall back to "." so the gate still works outside
		// a repository.
		root = "."
	}

	what := "frontend code quality validation checks (linting, formatting, typescript compiler typechecking, and tests)"
	why := "to guarantee that frontend codebase conforms to Next.js styling guidelines, typescript types compile without errors, and frontend tests pass"

	var dir string
	if _, err := os.Stat(filepath.Join(root, "frontend-next", "package.json")); err == nil {
		dir = filepath.Join(root, "frontend-next")
	} else if _, err := os.Stat(filepath.Join(root, "frontend", "package.json")); err == nil {
		dir = filepath.Join(root, "frontend")
	}

	if dir == "" {
		return Result{
			Gate:    g.Name(),
			Status:  "SKIP",
			Message: fmt.Sprintf("checked: %s | why: %s | status: SKIP - no frontend scaffolded yet", what, why),
		}
	}

	// Preflight: bun must be installed, otherwise every step would be misreported
	// as a generic '<step> check failed' when the real problem is a missing tool.
	if !toolAvailable("bun") {
		return Result{
			Gate:    g.Name(),
			Status:  "FAIL",
			Message: fmt.Sprintf("checked: %s | why: %s | status: FAIL - bun not found in PATH | debug: install bun (see https://bun.sh) and re-run the frontend gate", what, why),
		}
	}

	// Preflight: package.json must be readable and must declare every script the
	// gate runs, so a missing script is named explicitly.
	scripts, err := frontendScripts(dir)
	if err != nil {
		return Result{
			Gate:    g.Name(),
			Status:  "FAIL",
			Message: fmt.Sprintf("checked: %s | why: %s | status: FAIL - cannot read frontend package.json: %v | debug: verify %s exists and is valid JSON", what, why, err, filepath.Join(dir, "package.json")),
		}
	}
	var missing []string
	for _, step := range frontendSteps {
		if _, ok := scripts[step.script]; !ok {
			missing = append(missing, fmt.Sprintf("%q (required by step %q)", step.script, step.name))
		}
	}
	if len(missing) > 0 {
		return Result{
			Gate:    g.Name(),
			Status:  "FAIL",
			Message: fmt.Sprintf("checked: %s | why: %s | status: FAIL - package.json is missing required scripts: %s | debug: add the missing script(s) to %s", what, why, strings.Join(missing, ", "), filepath.Join(dir, "package.json")),
		}
	}

	// Run ALL steps and aggregate failures, so one report lists every failing
	// check (with an output snippet) instead of only the first one to fail.
	type stepFailure struct {
		step   frontendStep
		err    error
		output string
	}
	var failures []stepFailure
	for _, step := range frontendSteps {
		// #nosec G204
		cmd := ExecCommand("bun", "run", step.script)
		cmd.Dir = dir
		out, err := cmd.CombinedOutput()
		if err != nil {
			failures = append(failures, stepFailure{step: step, err: err, output: string(out)})
		}
	}

	if len(failures) > 0 {
		names := make([]string, 0, len(failures))
		debugCmds := make([]string, 0, len(failures))
		details := make([]string, 0, len(failures))
		for _, f := range failures {
			names = append(names, f.step.name)
			debugCmds = append(debugCmds, "bun run "+f.step.script)
			details = append(details, fmt.Sprintf("step %q (bun run %s) failed: %v | output: %q", f.step.name, f.step.script, f.err, truncateOutput(f.output, frontendSnippetLimit)))
		}
		return Result{
			Gate:   g.Name(),
			Status: "FAIL",
			Message: fmt.Sprintf("checked: %s | why: %s | status: FAIL - %d/%d frontend check(s) failed (%s) | details: %s | debug: run 'cd %s && %s' to view full error logs",
				what, why, len(failures), len(frontendSteps), strings.Join(names, ", "),
				strings.Join(details, " ;; "), dir, strings.Join(debugCmds, ", ")),
		}
	}

	return Result{
		Gate:    g.Name(),
		Status:  "PASS",
		Message: fmt.Sprintf("checked: %s | why: %s | status: OK - all frontend CI validation checks (lint, format, typecheck, tests) passed successfully", what, why),
	}
}

// frontendScripts reads the frontend package.json and returns its declared
// scripts (name -> command), used to validate the gate's step list.
func frontendScripts(dir string) (map[string]string, error) {
	// #nosec G304
	data, err := os.ReadFile(filepath.Join(dir, "package.json"))
	if err != nil {
		return nil, err
	}
	var pkg struct {
		Scripts map[string]string `json:"scripts"`
	}
	if err := json.Unmarshal(data, &pkg); err != nil {
		return nil, err
	}
	return pkg.Scripts, nil
}

// truncateOutput trims surrounding whitespace and cuts output to max runes,
// appending a marker when the snippet was shortened.
func truncateOutput(out string, max int) string {
	out = strings.TrimSpace(out)
	runes := []rune(out)
	if len(runes) <= max {
		return out
	}
	return string(runes[:max]) + "... (truncated)"
}
