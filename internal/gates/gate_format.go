/*
FormatGate validates Go code formatting (gofumpt and goimports).
If formatting violations are found, it directs the user to run 'make format'.
*/

package gates

import (
	"fmt"
	"strings"
)

// maxFormatOutputChars caps the tool output embedded in a FAIL message.
// Format tools print one offending file per line, so the tail of the output
// carries the file names that need to be surfaced.
const maxFormatOutputChars = 500

// FormatGate checks Go code formatting.
type FormatGate struct{}

func (g *FormatGate) Name() string { return "format" }

func (g *FormatGate) Run() Result {
	what := "Go source code files formatting conventions (using gofumpt and goimports)"
	why := "to enforce a consistent codebase layout, structure, and import sorting styling rules"

	// S6-SD-35 audit policy: a missing tool FAILS the gate. The previous
	// gofmt fallback silently downgraded the check, and goimports was skipped
	// outright whenever the tools were absent from PATH (e.g. bare environments
	// where Go dev tools live in $(go env GOPATH)/bin), turning a gap into a
	// false PASS. No fallback: missing tool => FAIL.
	for _, tool := range []string{"gofumpt", "goimports"} {
		if !toolAvailable(tool) {
			return Result{
				Gate:   g.Name(),
				Status: "FAIL",
				Message: fmt.Sprintf("checked: %s | why: %s | status: FAIL - format tool not found: %s | debug: run 'make tools' and ensure '$(go env GOPATH)/bin' is on PATH",
					what, why, tool),
			}
		}
	}

	var errors []string
	runDetails := []string{"gofumpt", "goimports"}

	args := append([]string{"-l"}, NewDirs...)
	if msg, err := runFormatTool("gofumpt", args, "gofumpt found unformatted files"); err != nil {
		errors = append(errors, err.Error()+".")
	} else if msg != "" {
		errors = append(errors, msg)
	}

	argsImports := append([]string{"-l", "-local", "social-network"}, NewDirs...)
	if msg, err := runFormatTool("goimports", argsImports, "goimports found import issues"); err != nil {
		errors = append(errors, err.Error()+".")
	} else if msg != "" {
		errors = append(errors, msg)
	}

	if len(errors) > 0 {
		return Result{
			Gate:    g.Name(),
			Status:  "FAIL",
			Message: fmt.Sprintf("checked: %s | why: %s | status: FAIL - %s | debug: run 'make format' to format all unstyled Go source files", what, why, strings.Join(errors, "; ")),
		}
	}

	return Result{
		Gate:    g.Name(),
		Status:  "PASS",
		Message: fmt.Sprintf("checked: %s | why: %s | status: OK - all files are correctly styled (verified via %s)", what, why, strings.Join(runDetails, " + ")),
	}
}

func runFormatTool(name string, args []string, failMsg string) (string, error) {
	// #nosec G204
	cmd := ExecCommand(name, args...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("%s error: %w (output: %q)", name, err, string(out))
	}
	if trimmed := strings.TrimSpace(string(out)); trimmed != "" {
		// S6-SD-35: surface the offending files instead of discarding the
		// violation list (tail of the output holds the file names).
		return fmt.Sprintf("%s: %s", failMsg, truncateTail(trimmed, maxFormatOutputChars)), nil
	}
	return "", nil
}

// truncateTail keeps at most max trailing characters of s, prefixing the cut
// with an ellipsis so it is clear the list was truncated.
func truncateTail(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return "..." + s[len(s)-max:]
}
