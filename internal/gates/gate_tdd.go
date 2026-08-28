/*
TDDGate enforces Test-Driven Development rules (Gate #6).
It checks every vertical slice feature package under the internal directory
and verifies strict per-file test coverage of both CQRS use-case directories:
'commands' and 'queries'.

Rules enforced per feature/<commands|queries> directory:
  - Every non-test .go source file must have a sibling '<name>_test.go'
    (a single aggregate test file no longer satisfies the gate).
  - Every *_test.go file must be non-empty and contain at least one
    'func Test' declaration (cheap strings.Contains scan).
  - Directories holding no Go files at all (e.g. .gitkeep-only placeholders)
    impose no requirement and are not a failure.
  - A missing 'commands' or 'queries' directory for an existing feature is
    skipped with an explicit note in the result message (never silently).

Waiver mechanism (S6-SD-35 pin-to-reality policy): currently-known gaps are
listed in tddWaivers, keyed by "<feature>/<subdir>". Gaps inside a waived
directory keep the gate at PASS but surface as explicit warnings in the
result message, each carrying its TODO(S6-SD-35) note. Any gap in a
directory that is NOT waived fails the gate. Remove a waiver entry once the
missing per-file tests land; the gate then enforces it as a hard failure.
*/

package gates

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// tddSubdirs are the CQRS use-case directories the gate inspects.
var tddSubdirs = []string{"commands", "queries"}

// tddWaivers pins currently-known test-coverage gaps so they surface as
// warnings instead of failing the live tree. Keys are "<feature>/<subdir>"
// paths relative to the internal directory; values are the waiver notes
// appended to every warning raised for that directory. Each note carries a
// TODO(S6-SD-35) marker tracked by the gates audit remediation. Gaps in any
// directory absent from this map fail the gate.
var tddWaivers = map[string]string{
	"chat/commands":   "TODO(S6-SD-35): add per-command tests",
	"comment/queries": "TODO(S6-SD-35): add per-query tests",
	"event/commands":  "TODO(S6-SD-35): add per-command tests",
	"follow/queries":  "TODO(S6-SD-35): mock_test.go is a helper without func Test; move mocks to a non-test file or add test funcs",
	"group/commands":  "TODO(S6-SD-35): add per-command tests",
	"group/queries":   "TODO(S6-SD-35): add per-query tests",
	"topic/queries":   "TODO(S6-SD-35): add per-query tests",
}

// TDDGate verifies per-file test coverage of feature code (Gate #6).
type TDDGate struct {
	InternalDir string // defaults to "internal"
}

func (g *TDDGate) Name() string { return "tdd" }

func (g *TDDGate) Run() Result {
	dir := g.InternalDir
	if dir == "" {
		dir = "internal"
	}

	what := "per-file test coverage of commands/ and queries/ sources for active feature packages"
	why := "to enforce Test-Driven Development (TDD) rules ensuring every use-case command and query source has a sibling test file with test functions"

	entries, err := os.ReadDir(dir)
	if err != nil {
		return Result{
			Gate:    g.Name(),
			Status:  "SKIP",
			Message: fmt.Sprintf("checked: %s | why: %s | status: SKIP - cannot read %s: %v", what, why, dir, err),
		}
	}

	var errs, warnings, notes []string
	for _, e := range entries {
		if !e.IsDir() || !isFeatureSlice(dir, e.Name()) {
			continue
		}
		feature := e.Name()
		for _, sub := range tddSubdirs {
			subDir := filepath.Join(dir, feature, sub)
			if _, err := os.Stat(subDir); os.IsNotExist(err) {
				notes = append(notes, fmt.Sprintf("skipped %s/%s (no %s/ directory)", feature, sub, sub))
				continue
			}
			key := feature + "/" + sub
			waiver, waived := tddWaivers[key]
			for _, gap := range checkTestCoverage(subDir) {
				if waived {
					warnings = append(warnings, fmt.Sprintf("WAIVED %s (%s)", gap, waiver))
					continue
				}
				errs = append(errs, gap)
			}
		}
	}

	var msg string
	if len(errs) > 0 {
		msg = fmt.Sprintf("checked: %s | why: %s | status: FAIL - %d unwaived test-coverage gap(s): %s",
			what, why, len(errs), strings.Join(errs, "; "))
	} else {
		detail := "all commands/ and queries/ sources have sibling test files with test functions"
		if len(warnings) > 0 {
			detail = fmt.Sprintf("all non-waived test-coverage requirements satisfied; %d gap(s) pinned via TODO(S6-SD-35)", len(warnings))
		}
		msg = fmt.Sprintf("checked: %s | why: %s | status: OK - %s", what, why, detail)
	}
	if len(warnings) > 0 {
		msg += " | warnings: " + strings.Join(warnings, "; ")
	}
	if len(notes) > 0 {
		msg += " | notes: " + strings.Join(notes, "; ")
	}
	if len(errs) > 0 {
		msg += " | debug: create a sibling <name>_test.go (non-empty, containing 'func Test') for each listed source, or pin an explicit TODO(S6-SD-35) waiver in tddWaivers"
		return Result{
			Gate:    g.Name(),
			Status:  "FAIL",
			Message: msg,
		}
	}
	return Result{
		Gate:    g.Name(),
		Status:  "PASS",
		Message: msg,
	}
}

// checkTestCoverage verifies strict per-file test mapping in a single
// commands/ or queries/ directory: every non-test .go source must have a
// sibling <name>_test.go, and every *_test.go must be non-empty and contain
// at least one 'func Test' declaration. Directories with no Go files at all
// (e.g. .gitkeep-only placeholders) impose no requirement.
func checkTestCoverage(dir string) []string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}

	var gaps []string
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		switch {
		case strings.HasSuffix(name, "_test.go"):
			if gap := checkTestFileContent(filepath.Join(dir, name)); gap != "" {
				gaps = append(gaps, gap)
			}
		case strings.HasSuffix(name, ".go"):
			testPath := filepath.Join(dir, strings.TrimSuffix(name, ".go")+"_test.go")
			if _, err := os.Stat(testPath); err != nil {
				gaps = append(gaps, fmt.Sprintf("%s: no sibling test file %s", filepath.Join(dir, name), filepath.Base(testPath)))
			}
		}
	}
	return gaps
}

// checkTestFileContent verifies a test file is non-empty and contains at
// least one 'func Test' declaration (cheap strings.Contains scan). It
// returns an empty string when the file satisfies both requirements.
func checkTestFileContent(path string) string {
	data, err := os.ReadFile(path) // #nosec G304 - path is a repository test file discovered by the gate
	if err != nil {
		return fmt.Sprintf("%s: unreadable test file: %v", path, err)
	}
	if strings.TrimSpace(string(data)) == "" {
		return path + ": test file is empty"
	}
	if !strings.Contains(string(data), "func Test") {
		return path + ": test file contains no 'func Test' declarations"
	}
	return ""
}
