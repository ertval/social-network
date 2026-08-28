/*
UnitTestGate runs Go unit tests (go test -race -timeout=5m <new_packages>) to ensure code correctness.

This gate intentionally collects no coverage data: adding -coverprofile would collide with
'make test', which writes coverage.out (Makefile: test target). Coverage is the coverage-delta
gate's responsibility.
*/

package gates

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

// unitTestTimeout bounds the go test run so a hung test cannot stall the pipeline.
const unitTestTimeout = "-timeout=5m"

// maxUnitTestSnippet limits the failure output kept in the Result message to the
// most relevant trailing diagnostics, keeping the report bounded.
const maxUnitTestSnippet = 500

// UnitTestGate runs the unit test suite.
type UnitTestGate struct{}

func (g *UnitTestGate) Name() string { return "go-test" }

func (g *UnitTestGate) Run() Result {
	what := "backend unit tests execution with the race detector"
	why := "to ensure backend logical correctness and check for concurrent data race conditions"

	args := append([]string{"test", "-race", unitTestTimeout}, NewPkgs...)
	// #nosec G204
	cmd := ExecCommand("go", args...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return Result{
			Gate:    g.Name(),
			Status:  "FAIL",
			Message: fmt.Sprintf("checked: %s | why: %s | status: FAIL - backend unit tests failed | output: %s | debug: run 'go test -race %s ./...' to identify and fix failures", what, why, tailSnippet(out), unitTestTimeout),
		}
	}

	return Result{
		Gate:    g.Name(),
		Status:  "PASS",
		Message: fmt.Sprintf("checked: %s | why: %s | status: OK - all backend unit tests passed successfully (%d packages)", what, why, len(NewPkgs)),
	}
}

// tailSnippet returns the trimmed tail (last maxUnitTestSnippet bytes) of raw test
// output, preserving UTF-8 rune boundaries. It returns a placeholder for empty output.
func tailSnippet(out []byte) string {
	s := strings.TrimSpace(string(out))
	if s == "" {
		return "(no output)"
	}
	if len(s) > maxUnitTestSnippet {
		snippet := s[len(s)-maxUnitTestSnippet:]
		// Drop any bytes of a UTF-8 sequence split by the cut.
		for len(snippet) > 0 && !utf8.RuneStart(snippet[0]) {
			snippet = snippet[1:]
		}
		s = "..." + snippet
	}
	return s
}
