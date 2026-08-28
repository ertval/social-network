package gates

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const (
	tddSrcFixture  = "package commands\n"
	tddTestFixture = "package commands\n\nfunc TestCreate(t *testing.T) {}\n"
)

func tddMkdir(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(path, 0o700); err != nil {
		t.Fatal(err)
	}
}

func tddWrite(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestTDDGate_NoFeatures(t *testing.T) {
	dir := t.TempDir()
	g := &TDDGate{InternalDir: dir}
	result := g.Run()
	if result.Status != "PASS" {
		t.Errorf("expected PASS, got %s: %s", result.Status, result.Message)
	}
}

func TestTDDGate_MissingTests(t *testing.T) {
	dir := t.TempDir()
	cmdDir := filepath.Join(dir, "user", "commands")
	tddMkdir(t, cmdDir)
	tddWrite(t, filepath.Join(cmdDir, "create.go"), tddSrcFixture)

	g := &TDDGate{InternalDir: dir}
	result := g.Run()
	if result.Status != "FAIL" {
		t.Errorf("expected FAIL for missing test files, got %s: %s", result.Status, result.Message)
	}
}

// TestTDDGate_PerFileMapping_TwoSourcesOneTest pins strict per-file mapping:
// one aggregate test file no longer satisfies the gate for N sources.
func TestTDDGate_PerFileMapping_TwoSourcesOneTest(t *testing.T) {
	dir := t.TempDir()
	cmdDir := filepath.Join(dir, "user", "commands")
	tddMkdir(t, cmdDir)
	tddWrite(t, filepath.Join(cmdDir, "create.go"), tddSrcFixture)
	tddWrite(t, filepath.Join(cmdDir, "delete.go"), tddSrcFixture)
	tddWrite(t, filepath.Join(cmdDir, "create_test.go"), tddTestFixture)

	g := &TDDGate{InternalDir: dir}
	result := g.Run()
	if result.Status != "FAIL" {
		t.Errorf("expected FAIL for untested delete.go, got %s: %s", result.Status, result.Message)
	}
	if !strings.Contains(result.Message, "delete.go") {
		t.Errorf("expected message to name the untested source, got: %s", result.Message)
	}
}

// TestTDDGate_QueriesUntestedSource pins that queries/ is inspected too.
func TestTDDGate_QueriesUntestedSource(t *testing.T) {
	dir := t.TempDir()
	queriesDir := filepath.Join(dir, "user", "queries")
	tddMkdir(t, queriesDir)
	tddWrite(t, filepath.Join(queriesDir, "get_profile.go"), tddSrcFixture)

	g := &TDDGate{InternalDir: dir}
	result := g.Run()
	if result.Status != "FAIL" {
		t.Errorf("expected FAIL for untested queries source, got %s: %s", result.Status, result.Message)
	}
	if !strings.Contains(result.Message, "get_profile.go") {
		t.Errorf("expected message to name the untested query source, got: %s", result.Message)
	}
}

func TestTDDGate_WithTests(t *testing.T) {
	dir := t.TempDir()
	cmdDir := filepath.Join(dir, "user", "commands")
	tddMkdir(t, cmdDir)
	tddWrite(t, filepath.Join(cmdDir, "create.go"), tddSrcFixture)
	tddWrite(t, filepath.Join(cmdDir, "create_test.go"), tddTestFixture)
	queriesDir := filepath.Join(dir, "user", "queries")
	tddMkdir(t, queriesDir)
	tddWrite(t, filepath.Join(queriesDir, "get_profile.go"), tddSrcFixture)
	tddWrite(t, filepath.Join(queriesDir, "get_profile_test.go"), tddTestFixture)

	g := &TDDGate{InternalDir: dir}
	result := g.Run()
	if result.Status != "PASS" {
		t.Errorf("expected PASS, got %s: %s", result.Status, result.Message)
	}
	if strings.Contains(result.Message, "warnings:") || strings.Contains(result.Message, "notes:") {
		t.Errorf("expected clean PASS message, got: %s", result.Message)
	}
}

// TestTDDGate_WaivedGapPassesWithWarning pins the waiver mechanism: a known
// gap in chat/commands keeps the gate at PASS but is named in the warnings.
func TestTDDGate_WaivedGapPassesWithWarning(t *testing.T) {
	dir := t.TempDir()
	cmdDir := filepath.Join(dir, "chat", "commands")
	tddMkdir(t, cmdDir)
	tddWrite(t, filepath.Join(cmdDir, "mark_as_read.go"), tddSrcFixture)

	g := &TDDGate{InternalDir: dir}
	result := g.Run()
	if result.Status != "PASS" {
		t.Errorf("expected PASS for waived gap, got %s: %s", result.Status, result.Message)
	}
	if !strings.Contains(result.Message, "mark_as_read.go") {
		t.Errorf("expected warning to name the waived gap, got: %s", result.Message)
	}
	if !strings.Contains(result.Message, "TODO(S6-SD-35)") {
		t.Errorf("expected warning to carry the TODO(S6-SD-35) marker, got: %s", result.Message)
	}
}

func TestTDDGate_EmptyTestFile(t *testing.T) {
	dir := t.TempDir()
	cmdDir := filepath.Join(dir, "user", "commands")
	tddMkdir(t, cmdDir)
	tddWrite(t, filepath.Join(cmdDir, "create.go"), tddSrcFixture)
	tddWrite(t, filepath.Join(cmdDir, "create_test.go"), "")

	g := &TDDGate{InternalDir: dir}
	result := g.Run()
	if result.Status != "FAIL" {
		t.Errorf("expected FAIL for empty test file, got %s: %s", result.Status, result.Message)
	}
	if !strings.Contains(result.Message, "test file is empty") {
		t.Errorf("expected message to flag the empty test file, got: %s", result.Message)
	}
}

func TestTDDGate_TestWithoutFuncTest(t *testing.T) {
	dir := t.TempDir()
	cmdDir := filepath.Join(dir, "user", "commands")
	tddMkdir(t, cmdDir)
	tddWrite(t, filepath.Join(cmdDir, "create.go"), tddSrcFixture)
	tddWrite(t, filepath.Join(cmdDir, "create_test.go"), "package commands\n")

	g := &TDDGate{InternalDir: dir}
	result := g.Run()
	if result.Status != "FAIL" {
		t.Errorf("expected FAIL for test file without func Test, got %s: %s", result.Status, result.Message)
	}
	if !strings.Contains(result.Message, "no 'func Test' declarations") {
		t.Errorf("expected message to flag missing func Test, got: %s", result.Message)
	}
}

// TestTDDGate_GitkeepOnlyDir pins that a placeholder directory with no Go
// files imposes no requirement.
func TestTDDGate_GitkeepOnlyDir(t *testing.T) {
	dir := t.TempDir()
	queriesDir := filepath.Join(dir, "user", "queries")
	tddMkdir(t, queriesDir)
	tddWrite(t, filepath.Join(queriesDir, ".gitkeep"), "")

	g := &TDDGate{InternalDir: dir}
	result := g.Run()
	if result.Status != "PASS" {
		t.Errorf("expected PASS for .gitkeep-only dir, got %s: %s", result.Status, result.Message)
	}
	if strings.Contains(result.Message, "warnings:") {
		t.Errorf("expected no warnings for .gitkeep-only dir, got: %s", result.Message)
	}
}

// TestTDDGate_MissingSubdirSkippedWithNote pins that a missing commands/ or
// queries/ directory is skipped with an explicit note, never silently.
func TestTDDGate_MissingSubdirSkippedWithNote(t *testing.T) {
	dir := t.TempDir()
	cmdDir := filepath.Join(dir, "user", "commands")
	tddMkdir(t, cmdDir)
	tddWrite(t, filepath.Join(cmdDir, "create.go"), tddSrcFixture)
	tddWrite(t, filepath.Join(cmdDir, "create_test.go"), tddTestFixture)
	// no queries/ directory created

	g := &TDDGate{InternalDir: dir}
	result := g.Run()
	if result.Status != "PASS" {
		t.Errorf("expected PASS when only subdir is missing, got %s: %s", result.Status, result.Message)
	}
	if !strings.Contains(result.Message, "notes: skipped user/queries (no queries/ directory)") {
		t.Errorf("expected explicit skip note for user/queries, got: %s", result.Message)
	}
}

func TestTDDGate_Errors(t *testing.T) {
	// checkTestCoverage with file instead of directory
	dir := t.TempDir()
	filepathFile := filepath.Join(dir, "file.txt")
	if err := os.WriteFile(filepathFile, []byte(""), 0o600); err != nil {
		t.Fatal(err)
	}
	res := checkTestCoverage(filepathFile)
	if res != nil {
		t.Errorf("expected nil for file path, got: %v", res)
	}

	// TDDGate with nonexistent dir
	g := &TDDGate{InternalDir: "/nonexistent"}
	result := g.Run()
	if result.Status != "SKIP" {
		t.Errorf("expected SKIP for nonexistent dir, got: %s", result.Status)
	}
}
