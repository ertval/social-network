/*
DAGGate validates the dependency rules of feature packages (D6).
It uses 'go-arch-lint check' if available, or falls back to standard Go
package list analysis that enforces the allowed dependency ordering (mirrored
from .go-arch-lint.yml), the isolation of the services/ modules, and
acyclicity via a depth-first search (DFS) cycle-detection algorithm.
*/

package gates

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"sort"
	"strings"
)

// dagModulePath must match the module path declared in go.mod. Feature
// dependency discovery and the services/ isolation check are keyed on it.
const dagModulePath = "social-network"

// dagImportPrefix is the canonical module-internal import prefix. Import
// paths reported by go list are module-absolute ("social-network/internal/…")
// regardless of where the InternalDir override points on disk, so dependency
// extraction is keyed on the module's canonical internal/ directory, while
// the go list pattern honours the InternalDir parameter (see
// scanInternalImports).
const dagImportPrefix = dagModulePath + "/internal/"

// allowedFeatureDeps mirrors the deps.mayDependOn section of
// .go-arch-lint.yml (the single source of truth): a feature slice may depend
// on itself, the shared layers (core, platform, pkg, config, gates) and only
// the feature slices listed below — nothing else. Keys are directory names
// under internal/ (the YAML spells them "<name>_slice").
//
// The fallback below re-checks these edges because cycle detection alone
// misses acyclic-but-forbidden imports (e.g. chat → follow). Feature slices
// absent from this map (marker-opted-in slices without a YAML entry yet) get
// no ordering rule, matching go-arch-lint, which is equally silent about
// packages outside every declared component; they are still cycle-checked.
//
// KEEP IN SYNC with .go-arch-lint.yml: TestDAGGateYAMLAllowedDepsDrift parses
// the YAML deps section and fails when the two drift apart.
var allowedFeatureDeps = map[string]map[string]bool{
	"user":    depSet("user", "core", "platform", "pkg", "config", "gates"),
	"follow":  depSet("follow", "user", "core", "platform", "pkg", "config", "gates"),
	"topic":   depSet("topic", "user", "core", "platform", "pkg", "config", "gates"),
	"comment": depSet("comment", "user", "topic", "core", "platform", "pkg", "config", "gates"),
	"group":   depSet("group", "user", "core", "platform", "pkg", "config", "gates"),
	"event":   depSet("event", "user", "group", "core", "platform", "pkg", "config", "gates"),
	"chat":    depSet("chat", "user", "core", "platform", "pkg", "config", "gates"),
	"oauth":   depSet("oauth", "user", "core", "platform", "pkg", "config", "gates"),
}

// depSet builds a lookup set from the given dependency names.
func depSet(names ...string) map[string]bool {
	set := make(map[string]bool, len(names))
	for _, name := range names {
		set[name] = true
	}
	return set
}

// sortedNames renders a dependency set sorted, for deterministic messages.
func sortedNames(set map[string]bool) string {
	names := make([]string, 0, len(set))
	for name := range set {
		names = append(names, name)
	}
	sort.Strings(names)
	return strings.Join(names, ", ")
}

// DAGGate validates D6 dependency DAG acyclicity (Gate #4).
// Primary: go-arch-lint. Fallback: go list + allowed-DAG ordering check,
// services/ isolation and DFS cycle detection.
type DAGGate struct {
	InternalDir string // defaults to "internal"
}

func (g *DAGGate) Name() string { return "d6-dag" }

func (g *DAGGate) Run() Result {
	what := "feature package dependency graph"
	why := "to enforce the D6 allowed dependency ordering, services/ isolation and acyclicity"

	// Try go-arch-lint first
	if toolAvailable("go-arch-lint") {
		cmd := ExecCommand("go-arch-lint", "check")
		out, err := cmd.CombinedOutput()
		if err != nil {
			return Result{
				Gate:    g.Name(),
				Status:  "FAIL",
				Message: fmt.Sprintf("checked: %s | why: %s | status: FAIL - go-arch-lint violations:\n%s | debug: run 'go-arch-lint check'", what, why, string(out)),
			}
		}
		return Result{
			Gate:    g.Name(),
			Status:  "PASS",
			Message: fmt.Sprintf("checked: %s | why: %s | status: OK - dependency graph is acyclic (verified via go-arch-lint)", what, why),
		}
	}

	// Fallback: go list + ordering + services isolation + DFS cycles
	return g.runFallback(what, why)
}

//nolint:gocognit // sequential collection of independent violation classes
func (g *DAGGate) runFallback(what, why string) Result {
	dir := g.InternalDir
	if dir == "" {
		dir = "internal"
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		return Result{
			Gate:    g.Name(),
			Status:  "SKIP",
			Message: fmt.Sprintf("checked: %s | why: %s | status: SKIP - cannot read %s: %v", what, why, dir, err),
		}
	}

	var features []string
	for _, e := range entries {
		if e.IsDir() && isFeatureSlice(dir, e.Name()) {
			features = append(features, e.Name())
		}
	}

	if len(features) == 0 {
		return Result{
			Gate:    g.Name(),
			Status:  "PASS",
			Message: fmt.Sprintf("checked: %s | why: %s | status: OK - no feature slices yet (pre-migration, verified via fallback)", what, why),
		}
	}

	deps := make(map[string][]string)
	var violations []string

	for _, feature := range features {
		sliceDeps, svcImports, err := scanInternalImports(dir, feature)
		if err != nil {
			// A feature whose dependencies cannot be determined must fail
			// the gate, never pass by silent absence from the graph.
			violations = append(violations, fmt.Sprintf("GO LIST ERROR: %s: %v", feature, err))
			continue
		}
		deps[feature] = sliceDeps

		for _, svc := range svcImports {
			violations = append(violations, fmt.Sprintf(
				"SERVICE ISOLATION: %s imports %s — feature slices must not depend on the services/ modules",
				feature, svc,
			))
		}

		// Ordering: every feature→dep edge must be in the allowed DAG
		// mirrored from .go-arch-lint.yml (cycle detection alone misses
		// acyclic-but-forbidden edges such as chat → follow).
		allowed, known := allowedFeatureDeps[feature]
		if !known {
			continue
		}
		for _, dep := range sliceDeps {
			if !allowed[dep] {
				violations = append(violations, fmt.Sprintf(
					"FORBIDDEN DEP: %s → %s (allowed for %s: %s) — see deps in .go-arch-lint.yml",
					feature, dep, feature, sortedNames(allowed),
				))
			}
		}
	}

	violations = append(violations, detectCycles(features, deps)...)

	if len(violations) > 0 {
		return Result{
			Gate:    g.Name(),
			Status:  "FAIL",
			Message: fmt.Sprintf("checked: %s | why: %s | status: FAIL - %s | debug: run 'go list -json' on the feature packages and compare with deps in .go-arch-lint.yml", what, why, strings.Join(violations, "; ")),
		}
	}
	return Result{
		Gate:    g.Name(),
		Status:  "PASS",
		Message: fmt.Sprintf("checked: %s | why: %s | status: OK - dependency graph respects the allowed DAG ordering, keeps services/ isolated and is acyclic (verified via fallback)", what, why),
	}
}

// detectCycles runs a depth-first search over the feature dependency graph
// and reports back edges as CIRCULAR violations with the full cycle path.
func detectCycles(features []string, deps map[string][]string) []string {
	const (
		white = 0 // unvisited
		gray  = 1 // in current path
		black = 2 // fully processed
	)
	color := make(map[string]int)
	parent := make(map[string]string)

	var dfs func(node string) []string
	dfs = func(node string) []string {
		color[node] = gray
		for _, dep := range deps[node] {
			switch color[dep] {
			case gray:
				// Back edge → cycle. Build path.
				path := []string{dep, node}
				cur := node
				for cur != dep {
					cur = parent[cur]
					if cur == "" {
						break
					}
					path = append(path, cur)
				}
				// Reverse for readability
				for i, j := 0, len(path)-1; i < j; i, j = i+1, j-1 {
					path[i], path[j] = path[j], path[i]
				}
				return []string{"CIRCULAR: " + strings.Join(path, " → ")}
			case white:
				parent[dep] = node
				if errs := dfs(dep); len(errs) > 0 {
					return errs
				}
			}
		}
		color[node] = black
		return nil
	}

	var errors []string
	for _, feature := range features {
		if color[feature] == white {
			if errs := dfs(feature); len(errs) > 0 {
				errors = append(errors, errs...)
			}
		}
	}
	return errors
}

type goListPkg struct {
	Imports []string `json:"Imports"`
}

// scanInternalImports runs 'go list -json' for one feature slice and splits
// the discovered imports into:
//   - deps: the internal directories (other than the slice itself and the
//     shared skipDirs) that the slice's packages import — the edges checked
//     against allowedFeatureDeps and the cycle detector;
//   - svcImports: imports of the services/ modules. services/ holds separate
//     Go modules (own go.mod files, no replace in the root go.mod), so it is
//     invisible to go-arch-lint (workdir internal) and to the internal/
//     prefix match; feature slices must never import it.
//
// The go list pattern is derived from dir (the internal directory, e.g.
// "internal"), so a custom InternalDir is honoured when listing packages;
// the import edges are then matched against dagImportPrefix. A 'go list'
// failure is returned as an error (with the tool's stderr when available)
// instead of being silently swallowed.
func scanInternalImports(dir, feature string) (deps, svcImports []string, err error) {
	cmd := ExecCommand("go", "list", "-json", dagModulePath+"/"+dir+"/"+feature+"/...")
	out, err := cmd.Output()
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) && len(exitErr.Stderr) > 0 {
			err = fmt.Errorf("%w: %s", err, strings.TrimSpace(string(exitErr.Stderr)))
		}
		return nil, nil, err
	}

	seen := make(map[string]bool)
	seenSvc := make(map[string]bool)
	dec := json.NewDecoder(strings.NewReader(string(out)))
	for dec.More() {
		var pkg goListPkg
		if err := dec.Decode(&pkg); err != nil {
			break // tolerate unparsable trailing output, matching prior behaviour
		}
		for _, imp := range pkg.Imports {
			if strings.HasPrefix(imp, dagModulePath+"/services/") {
				if !seenSvc[imp] {
					seenSvc[imp] = true
					svcImports = append(svcImports, imp)
				}
				continue
			}
			if !strings.HasPrefix(imp, dagImportPrefix) {
				continue
			}
			dep := strings.TrimPrefix(imp, dagImportPrefix)
			dep = strings.SplitN(dep, "/", 2)[0]
			if dep == feature || skipDirs[dep] || seen[dep] {
				continue
			}
			seen[dep] = true
			deps = append(deps, dep)
		}
	}
	//nolint:nilerr
	return deps, svcImports, nil
}

// getFeatureDeps returns the internal directories (feature slices) that this
// feature imports, honouring the dir parameter when building the go list
// pattern. The DAG gate fallback uses scanInternalImports, which additionally
// surfaces services/ module imports; this wrapper remains for callers that
// only need the slice-level dependency edges.
func getFeatureDeps(dir, feature string) ([]string, error) {
	deps, _, err := scanInternalImports(dir, feature)
	return deps, err
}
