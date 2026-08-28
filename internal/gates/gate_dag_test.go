package gates

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func TestDAGGate_Run(t *testing.T) {
	oldExec := ExecCommand
	oldLook := lookPath
	defer func() {
		ExecCommand = oldExec
		lookPath = oldLook
	}()
	ExecCommand = mockExecCommand

	g := &DAGGate{}

	// 1. Tool available, PASS
	lookPath = func(name string) (string, error) { return name, nil }
	t.Setenv("MOCK_FAIL", "0")
	res := g.Run()
	if res.Status != "PASS" {
		t.Errorf("expected DAG tool PASS, got: %s (%s)", res.Status, res.Message)
	}

	// 2. Tool available, FAIL
	t.Setenv("MOCK_FAIL", "1")
	res = g.Run()
	if res.Status != "FAIL" {
		t.Errorf("expected DAG tool FAIL, got: %s", res.Status)
	}

	// 3. Tool missing, fallback cycle detection FAIL
	lookPath = func(name string) (string, error) { return "", errors.New("missing") }
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "user"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "follow"), 0o700); err != nil {
		t.Fatal(err)
	}
	g.InternalDir = dir
	t.Setenv("MOCK_FAIL", "0")
	t.Setenv("MOCK_CYCLE", "1")
	res = g.Run()
	if res.Status != "FAIL" {
		t.Errorf("expected cycle detection FAIL, got: %s (%s)", res.Status, res.Message)
	}
	if !strings.Contains(res.Message, "CIRCULAR") {
		t.Errorf("expected circular path in message, got: %s", res.Message)
	}
	// The fallback must also flag the acyclic-but-forbidden half of the
	// cycle fixture: user is the leaf slice, so user → follow violates the
	// allowed DAG ordering even though cycle detection alone would report it.
	if !strings.Contains(res.Message, "FORBIDDEN DEP: user → follow") {
		t.Errorf("expected ordering violation for user → follow in message, got: %s", res.Message)
	}
}

// dagFallbackFixture scaffolds a temp internal directory with one subdir per
// feature key, overrides lookPath so the DAG gate takes its fallback path,
// and stubs ExecCommand so every 'go list -json' pattern containing
// "/<feature>/..." answers with the JSON for the registered imports.
// Features named in failFeatures get a failing 'go list' (exit 1 + stderr)
// instead, to exercise go-list error surfacing.
func dagFallbackFixture(t *testing.T, imports map[string][]string, failFeatures ...string) *DAGGate {
	t.Helper()

	dir := t.TempDir()
	for feature := range imports {
		if err := os.MkdirAll(filepath.Join(dir, feature), 0o700); err != nil {
			t.Fatal(err)
		}
	}

	failSet := make(map[string]bool, len(failFeatures))
	for _, f := range failFeatures {
		failSet[f] = true
	}

	oldExec := ExecCommand
	oldLook := lookPath
	t.Cleanup(func() {
		ExecCommand = oldExec
		lookPath = oldLook
	})
	lookPath = func(string) (string, error) { return "", errors.New("go-arch-lint missing") }
	ExecCommand = func(command string, args ...string) *exec.Cmd {
		if command == "go" && len(args) >= 2 && args[0] == "list" {
			pattern := args[len(args)-1]
			for feature, featureImports := range imports {
				if !strings.Contains(pattern, "/"+feature+"/...") {
					continue
				}
				if failSet[feature] {
					return exec.CommandContext(context.Background(), "sh", "-c",
						"echo 'go: cannot load package' >&2; exit 1")
				}
				payload, err := json.Marshal(struct {
					Imports []string `json:"Imports"`
				}{featureImports})
				if err != nil {
					t.Fatalf("marshal go list payload: %v", err)
				}
				return exec.CommandContext(context.Background(), "sh", "-c", "echo '"+string(payload)+"'")
			}
		}
		return exec.CommandContext(context.Background(), "sh", "-c", `echo '{"Imports": []}'`)
	}

	return &DAGGate{InternalDir: dir}
}

func TestDAGGate_FallbackForbiddenChatFollow(t *testing.T) {
	// The headline regression: chat → follow/store is acyclic
	// (chat → follow → user), so the old cycle-only fallback PASSED it while
	// go-arch-lint FAILED it. The ordering check must FAIL it.
	g := dagFallbackFixture(t, map[string][]string{
		"user":   nil,
		"follow": {"social-network/internal/user"},
		"chat":   {"social-network/internal/follow/store"},
	})
	res := g.Run()
	if res.Status != "FAIL" {
		t.Fatalf("expected FAIL for forbidden chat → follow, got: %s (%s)", res.Status, res.Message)
	}
	if !strings.Contains(res.Message, "FORBIDDEN DEP: chat → follow") {
		t.Errorf("expected ordering violation for chat → follow, got: %s", res.Message)
	}
	if !strings.Contains(res.Message, ".go-arch-lint.yml") {
		t.Errorf("expected message to point at .go-arch-lint.yml, got: %s", res.Message)
	}
}

func TestDAGGate_FallbackOrderingAllowedPasses(t *testing.T) {
	// All edges below are in the allowed DAG mirrored from .go-arch-lint.yml
	// (including event → group, the mirror image of the forbidden group →
	// event edge) — the gate must not raise false positives on them.
	g := dagFallbackFixture(t, map[string][]string{
		"user":    nil,
		"follow":  {"social-network/internal/user"},
		"comment": {"social-network/internal/user", "social-network/internal/topic"},
		"group":   {"social-network/internal/user"},
		"event":   {"social-network/internal/user", "social-network/internal/group"},
		"chat":    {"social-network/internal/user"},
		"oauth":   {"social-network/internal/user"},
	})
	res := g.Run()
	if res.Status != "PASS" {
		t.Errorf("expected PASS for allowed dependency edges, got: %s (%s)", res.Status, res.Message)
	}
}

func TestDAGGate_FallbackForbiddenGroupEvent(t *testing.T) {
	// group mayDependOn does not list event (only event → group is allowed),
	// so group → event must fail the ordering check.
	g := dagFallbackFixture(t, map[string][]string{
		"user":  nil,
		"event": {"social-network/internal/user"},
		"group": {"social-network/internal/event"},
	})
	res := g.Run()
	if res.Status != "FAIL" {
		t.Fatalf("expected FAIL for forbidden group → event, got: %s (%s)", res.Status, res.Message)
	}
	if !strings.Contains(res.Message, "FORBIDDEN DEP: group → event") {
		t.Errorf("expected ordering violation for group → event, got: %s", res.Message)
	}
}

func TestDAGGate_FallbackForbiddenUserFollow(t *testing.T) {
	// user is the leaf slice: depending on follow is over-permissive even
	// though it creates no cycle.
	g := dagFallbackFixture(t, map[string][]string{
		"user":   {"social-network/internal/follow"},
		"follow": nil,
	})
	res := g.Run()
	if res.Status != "FAIL" {
		t.Fatalf("expected FAIL for over-permissive user → follow, got: %s (%s)", res.Status, res.Message)
	}
	if !strings.Contains(res.Message, "FORBIDDEN DEP: user → follow") {
		t.Errorf("expected ordering violation for user → follow, got: %s", res.Message)
	}
}

func TestDAGGate_FallbackServicesIsolation(t *testing.T) {
	// services/notifications is a separate Go module invisible to
	// go-arch-lint and to the internal/ prefix match; the fallback must
	// still fail any feature importing it.
	g := dagFallbackFixture(t, map[string][]string{
		"user": nil,
		"chat": {"social-network/internal/user", "social-network/services/notifications"},
	})
	res := g.Run()
	if res.Status != "FAIL" {
		t.Fatalf("expected FAIL for services/ import from a feature slice, got: %s (%s)", res.Status, res.Message)
	}
	if !strings.Contains(res.Message, "SERVICE ISOLATION") ||
		!strings.Contains(res.Message, "social-network/services/notifications") {
		t.Errorf("expected services isolation violation, got: %s", res.Message)
	}
	if strings.Contains(res.Message, "FORBIDDEN DEP") {
		t.Errorf("chat → user is allowed; unexpected ordering violation, got: %s", res.Message)
	}
}

func TestDAGGate_FallbackGoListErrorFails(t *testing.T) {
	// A feature whose dependencies cannot be listed must FAIL the gate, not
	// silently drop out of the graph and let it pass.
	g := dagFallbackFixture(t, map[string][]string{
		"user":  nil,
		"chat":  {"social-network/internal/user"},
		"event": nil,
	}, "event")
	res := g.Run()
	if res.Status != "FAIL" {
		t.Fatalf("expected FAIL when go list errors, got: %s (%s)", res.Status, res.Message)
	}
	if !strings.Contains(res.Message, "GO LIST ERROR: event") {
		t.Errorf("expected surfaced go list error for event, got: %s", res.Message)
	}
}

func TestDAGGate_FallbackInternalDirRespected(t *testing.T) {
	oldExec := ExecCommand
	oldLook := lookPath
	t.Cleanup(func() {
		ExecCommand = oldExec
		lookPath = oldLook
	})
	lookPath = func(string) (string, error) { return "", errors.New("go-arch-lint missing") }

	dir := t.TempDir()
	for _, feature := range []string{"user", "chat"} {
		if err := os.MkdirAll(filepath.Join(dir, feature), 0o700); err != nil {
			t.Fatal(err)
		}
	}

	var gotPatterns []string
	ExecCommand = func(command string, args ...string) *exec.Cmd {
		if command == "go" && len(args) >= 2 && args[0] == "list" {
			gotPatterns = append(gotPatterns, args[len(args)-1])
		}
		return exec.CommandContext(context.Background(), "sh", "-c",
			`echo '{"Imports": ["social-network/internal/user"]}'`)
	}

	g := &DAGGate{InternalDir: dir}
	res := g.Run()
	if res.Status != "PASS" {
		t.Fatalf("expected PASS for allowed deps under a custom internal dir, got: %s (%s)", res.Status, res.Message)
	}
	if !strings.Contains(res.Message, "verified via fallback") {
		t.Errorf("expected the fallback path to run, got: %s", res.Message)
	}
	if len(gotPatterns) != 2 {
		t.Fatalf("expected go list to be called for both features, got patterns: %v", gotPatterns)
	}
	for _, pattern := range gotPatterns {
		// The InternalDir param must flow into the go list pattern: with the
		// old hardcoded "social-network/internal/<feature>/..." the custom
		// directory would never appear.
		if !strings.Contains(pattern, dir) ||
			(!strings.HasSuffix(pattern, "/user/...") && !strings.HasSuffix(pattern, "/chat/...")) {
			t.Errorf("go list pattern %q does not derive from custom InternalDir %q", pattern, dir)
		}
	}
}

// TestDAGGateYAMLAllowedDepsDrift keeps allowedFeatureDeps in sync with the
// deps.mayDependOn section of .go-arch-lint.yml — the single source of truth.
// It parses the YAML directly (single-line "{ mayDependOn: [...] }" entries)
// so the Go map cannot drift from the config the primary check enforces.
func TestDAGGateYAMLAllowedDepsDrift(t *testing.T) {
	ymlPath := filepath.Join("..", "..", ".go-arch-lint.yml")
	data, err := os.ReadFile(ymlPath)
	if err != nil {
		t.Fatalf("cannot read .go-arch-lint.yml: %v", err)
	}

	// Matches lines like:
	//   chat_slice: { mayDependOn: [chat_slice, user_slice, core, platform, pkg, config, gates] }
	//   oauth_slice: { mayDependOn: [...], anyVendorDeps: true }
	entryRe := regexp.MustCompile(`(?m)^[ \t]*([A-Za-z0-9_]+):[ \t]*\{[ \t]*mayDependOn:[ \t]*\[([^\]]*)\]`)

	yamlDeps := make(map[string]map[string]bool)
	for _, match := range entryRe.FindAllStringSubmatch(string(data), -1) {
		name := strings.TrimSuffix(match[1], "_slice")
		set := make(map[string]bool)
		for _, dep := range strings.Split(match[2], ",") {
			dep = strings.TrimSpace(dep)
			if dep == "" {
				continue
			}
			set[strings.TrimSuffix(dep, "_slice")] = true
		}
		yamlDeps[name] = set
	}
	if len(yamlDeps) == 0 {
		t.Fatal("no mayDependOn entries parsed from .go-arch-lint.yml — YAML format changed?")
	}

	for name, want := range yamlDeps {
		got, ok := allowedFeatureDeps[name]
		if !ok {
			t.Errorf(".go-arch-lint.yml defines mayDependOn for %q but allowedFeatureDeps has no entry", name)
			continue
		}
		for dep := range want {
			if !got[dep] {
				t.Errorf("%s: allowedFeatureDeps is missing %q (present in .go-arch-lint.yml)", name, dep)
			}
		}
		for dep := range got {
			if !want[dep] {
				t.Errorf("%s: allowedFeatureDeps has extra %q (absent from .go-arch-lint.yml)", name, dep)
			}
		}
	}
	for name := range allowedFeatureDeps {
		if _, ok := yamlDeps[name]; !ok {
			t.Errorf("allowedFeatureDeps has entry for %q but .go-arch-lint.yml has no mayDependOn for it", name)
		}
	}
}
