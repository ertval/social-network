/*
LayoutGate validates the physical structure of vertical slice feature packages (D1).
It ensures each feature folder under the internal directory has the required
structure: a main feature file (<feature>.go) and subdirectories for commands,
queries, transport, and store.

Feature slices are allowlisted (knownFeatures in features.go) or opted in via a
`.feature-slice` marker file; unknown directories are skipped entirely. Per
slice the gate requires a non-empty `<feature>.go`, commands/ and queries/
directories holding at least one non-test .go file, non-empty
transport/http.go and store/sqlite.go, and transport/ws.go only for websocket
features (chat, group).

Marker gating: an incomplete slice without a marker is pinned as a warning
(PASS with a TODO(S6-SD-35) note listing what is missing); a marked incomplete
slice is an explicit opt-in to completeness enforcement and FAILs the gate.
A file where a directory is expected FAILs regardless of any marker.
*/

package gates

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// LayoutGate validates D1 vertical slice layout (Gate #2).
type LayoutGate struct {
	InternalDir string // defaults to "internal"
}

func (g *LayoutGate) Name() string { return "d1-layout" }

// layoutFindings separates soft gaps (incomplete slice content, pinned as a
// warning unless the slice carries a marker) from hard failures (structural
// violations that FAIL the gate regardless of any marker).
type layoutFindings struct {
	missing []string // slice content that is missing or empty
	hard    []string // structural violations: file-where-dir, unexpected ws.go
}

// nonEmptyFile reports whether path exists as a non-directory file with size > 0.
func nonEmptyFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir() && info.Size() > 0
}

// hasGoContent reports whether dir directly contains at least one non-test .go
// file. Placeholder-only dirs (e.g. just a .gitkeep) do not count as content.
func hasGoContent(dir string) bool {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false
	}
	for _, e := range entries {
		n := e.Name()
		if strings.HasSuffix(n, ".go") && !strings.HasSuffix(n, "_test.go") {
			return true
		}
	}
	return false
}

// hasFeatureMarker reports whether the feature dir carries a .feature-slice
// marker file (explicit opt-in to completeness enforcement).
func hasFeatureMarker(featureDir string) bool {
	_, err := os.Stat(filepath.Join(featureDir, featureMarker))
	return err == nil
}

// checkFeatureLayout validates one feature slice against the vertical slice
// layout contract:
//   - non-empty <feature>.go entrypoint
//   - commands/ and queries/ are directories (not files) holding >= 1
//     non-test .go file (a lone .gitkeep does not count)
//   - non-empty transport/http.go and store/sqlite.go
//   - transport/ws.go required for websocket features (chat, group) and
//     forbidden everywhere else
func checkFeatureLayout(featureDir, name string) layoutFindings {
	var f layoutFindings

	if !nonEmptyFile(filepath.Join(featureDir, name+".go")) {
		f.missing = append(f.missing, name+".go (missing or empty)")
	}

	for _, d := range []string{"commands", "queries"} {
		path := filepath.Join(featureDir, d)
		info, err := os.Stat(path)
		switch {
		case err != nil:
			f.missing = append(f.missing, d+"/ (missing)")
		case !info.IsDir():
			f.hard = append(f.hard, d+" exists but is a file, not a directory")
		case !hasGoContent(path):
			f.missing = append(f.missing, d+"/ (no non-test .go files)")
		}
	}

	for _, rel := range []string{"transport/http.go", "store/sqlite.go"} {
		if !nonEmptyFile(filepath.Join(featureDir, rel)) {
			f.missing = append(f.missing, rel+" (missing or empty)")
		}
	}

	ws := filepath.Join(featureDir, "transport", "ws.go")
	if wsFeatures[name] {
		if !nonEmptyFile(ws) {
			f.missing = append(f.missing, "transport/ws.go (missing or empty)")
		}
	} else if _, err := os.Stat(ws); err == nil {
		f.hard = append(f.hard, "transport/ws.go exists but only chat and group expose a websocket transport")
	}

	return f
}

func (g *LayoutGate) Run() Result {
	dir := g.InternalDir
	if dir == "" {
		dir = "internal"
	}

	what := "presence of active feature packages and core vertical slice directories (commands, queries, transport, store)"
	why := "to enforce the physical vertical slice layout pattern (CQRS + transport/store separation)"

	entries, err := os.ReadDir(dir)
	if err != nil {
		return Result{
			Gate:    g.Name(),
			Status:  "SKIP",
			Message: fmt.Sprintf("checked: %s | why: %s | status: SKIP - cannot read %s: %v", what, why, dir, err),
		}
	}

	var (
		skipped  []string // dirs under internal/ that are not feature slices
		failures []string // hard FAILs: structural violations, marked incomplete slices
		warnings []string // unmarked incomplete slices, pinned as TODO(S6-SD-35)
	)

	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		name := e.Name()
		if !isFeatureSlice(dir, name) {
			// Allowlist gating: unknown dirs are skipped from this gate entirely.
			skipped = append(skipped, name)
			continue
		}

		featureDir := filepath.Join(dir, name)
		findings := checkFeatureLayout(featureDir, name)

		for _, h := range findings.hard {
			failures = append(failures, fmt.Sprintf("%s: %s", featureDir, h))
		}

		if len(findings.missing) == 0 {
			continue
		}
		if hasFeatureMarker(featureDir) {
			// A marker on an incomplete slice is an explicit opt-in to
			// completeness enforcement → FAIL instead of a pinned warning.
			failures = append(failures, fmt.Sprintf("%s: incomplete feature slice but carries a %s marker (explicit opt-in to completeness enforcement): missing %s",
				featureDir, featureMarker, strings.Join(findings.missing, ", ")))
			continue
		}
		// No marker → pin current incompleteness as a warning; gate still passes.
		warnings = append(warnings, fmt.Sprintf("%s: missing %s", featureDir, strings.Join(findings.missing, ", ")))
	}

	skipNote := ""
	if len(skipped) > 0 {
		skipNote = " | notes: skipped (not feature slices): " + strings.Join(skipped, ", ")
	}

	if len(failures) > 0 {
		return Result{
			Gate:   g.Name(),
			Status: "FAIL",
			Message: fmt.Sprintf("checked: %s | why: %s | status: FAIL - %s | debug: run 'tree %s' or verify vertical slice directory structure; a marked (%s) incomplete slice is an explicit opt-in that FAILs this gate%s",
				what, why, strings.Join(failures, "; "), dir, featureMarker, skipNote),
		}
	}

	if len(warnings) > 0 {
		return Result{
			Gate:   g.Name(),
			Status: "PASS",
			Message: fmt.Sprintf("checked: %s | why: %s | status: OK (with warnings) - incomplete feature slices pinned as warnings (PASS): TODO(S6-SD-35): %s | debug: complete the listed slices or add a %s marker to explicitly opt in (a marked incomplete slice FAILs this gate)%s",
				what, why, strings.Join(warnings, "; "), featureMarker, skipNote),
		}
	}

	return Result{
		Gate:   g.Name(),
		Status: "PASS",
		Message: fmt.Sprintf("checked: %s | why: %s | status: OK - all active features contain expected vertical slice subfolders%s",
			what, why, skipNote),
	}
}
