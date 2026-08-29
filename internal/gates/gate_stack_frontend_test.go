package gates

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestStackGate_Pass_WithValidFrontend(t *testing.T) {
	dir := createMockStack(t, compliantGoMod, compliantEnv, true, "frontend-next", compliantPkg, true)

	res := newStackGate(dir, "frontend-next").Run()
	if res.Status != "PASS" {
		t.Errorf("expected PASS, got %s: %s", res.Status, res.Message)
	}

	if !strings.Contains(res.Message, "status: OK") || !strings.Contains(res.Message, "Next.js/Bun verified") {
		t.Errorf("expected Next.js/Bun verified in output, got: %s", res.Message)
	}
}

func TestStackGate_Skip_MissingFrontend(t *testing.T) {
	dir := createMockStack(t, compliantGoMod, compliantEnv, true, "", "", false)

	res := newStackGate(dir, "").Run()
	if res.Status != "SKIP" {
		t.Errorf("expected SKIP, got %s: %s", res.Status, res.Message)
	}
	if !strings.Contains(res.Message, "frontend is not scaffolded yet") {
		t.Errorf("expected 'frontend is not scaffolded yet' in message, got: %s", res.Message)
	}
	if strings.Contains(res.Message, "status: OK") {
		t.Errorf("missing frontend must not report OK, got: %s", res.Message)
	}
}

func TestStackGate_Fail_MissingPlatform(t *testing.T) {
	dir := createMockStack(t, compliantGoMod, compliantEnv, false, "", "", false)

	res := newStackGate(dir, "").Run()
	if res.Status != "FAIL" {
		t.Errorf("expected FAIL, got %s: %s", res.Status, res.Message)
	}
	if !strings.Contains(res.Message, "missing internal/platform directory") {
		t.Errorf("expected platform dir error, got: %s", res.Message)
	}
}

func TestStackGate_Fail_PlatformFileNotDir(t *testing.T) {
	dir := createMockStack(t, compliantGoMod, compliantEnv, false, "", "", false)
	writeRepoFile(t, dir, filepath.Join("internal", "platform"), "this is a file, not a dir")

	res := newStackGate(dir, "").Run()
	if res.Status != "FAIL" {
		t.Errorf("expected FAIL, got %s: %s", res.Status, res.Message)
	}
	if !strings.Contains(res.Message, "internal/platform is not a directory") {
		t.Errorf("expected not-a-directory error, got: %s", res.Message)
	}
}

func TestStackGate_Fail_PlatformMissingSubdir(t *testing.T) {
	dir := createMockStack(t, compliantGoMod, compliantEnv, false, "", "", false)
	// Only the database subdir (with its sqlite.go fixture) is scaffolded.
	writeRepoFile(t, dir, filepath.Join("internal", "platform", "database", "sqlite.go"), sqliteFixture(1, true, true))

	res := newStackGate(dir, "").Run()
	if res.Status != "FAIL" {
		t.Errorf("expected FAIL, got %s: %s", res.Status, res.Message)
	}
	if !strings.Contains(res.Message, "missing internal/platform/eventbus directory") {
		t.Errorf("expected missing subdir error, got: %s", res.Message)
	}
}

func TestStackGate_Fail_InvalidFrontend(t *testing.T) {
	// Missing bun lockfile
	dir := createMockStack(t, compliantGoMod, compliantEnv, true, "frontend", compliantPkg, false)

	res := newStackGate(dir, "frontend").Run()
	if res.Status != "FAIL" {
		t.Errorf("expected FAIL, got %s: %s", res.Status, res.Message)
	}
	if !strings.Contains(res.Message, "Bun lockfile") {
		t.Errorf("expected missing lockfile error, got: %s", res.Message)
	}
}

func TestStackGate_Fail_EmptyBunLock(t *testing.T) {
	dir := createMockStack(t, compliantGoMod, compliantEnv, true, "frontend-next", compliantPkg, false)
	writeRepoFile(t, dir, filepath.Join("frontend-next", "bun.lock"), "")

	res := newStackGate(dir, "frontend-next").Run()
	if res.Status != "FAIL" {
		t.Errorf("expected FAIL, got %s: %s", res.Status, res.Message)
	}
	if !strings.Contains(res.Message, "empty (0 bytes)") {
		t.Errorf("expected empty lockfile error, got: %s", res.Message)
	}
}

func TestStackGate_Pass_EmptyLockbWithValidLock(t *testing.T) {
	dir := createMockStack(t, compliantGoMod, compliantEnv, true, "frontend-next", compliantPkg, false)
	writeRepoFile(t, dir, filepath.Join("frontend-next", "bun.lockb"), "")
	writeRepoFile(t, dir, filepath.Join("frontend-next", "bun.lock"), nonEmptyBunLock)

	res := newStackGate(dir, "frontend-next").Run()
	if res.Status != "PASS" {
		t.Errorf("expected PASS, got %s: %s", res.Status, res.Message)
	}
}

func TestStackGate_HasDependency(t *testing.T) {
	pkg := pkgJSON{
		Dependencies:    map[string]string{"next": "^14.0.0"},
		DevDependencies: map[string]string{"typescript": "^5.0.0"},
	}

	if !hasDependency(pkg, "next") {
		t.Error("expected next in dependencies")
	}
	if !hasDependency(pkg, "typescript") {
		t.Error("expected typescript in devDependencies")
	}
	if hasDependency(pkg, "nonexistent") {
		t.Error("expected false for missing dep")
	}

	// Nil maps
	pkg2 := pkgJSON{}
	if hasDependency(pkg2, "anything") {
		t.Error("expected false for empty pkg")
	}

	// Nil Dependencies, non-nil DevDependencies
	pkg3 := pkgJSON{DevDependencies: map[string]string{"typescript": "^5.0.0"}}
	if !hasDependency(pkg3, "typescript") {
		t.Error("expected typescript in devDependencies")
	}
}
