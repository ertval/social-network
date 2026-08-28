package gates

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// writeFixture writes a Go file with the given slash separated relative path
// under dir, creating parent directories as needed.
func writeFixture(t *testing.T, dir, rel, code string) {
	t.Helper()
	path := filepath.Join(dir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(code), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestBoundariesGate_ForbiddenImport(t *testing.T) {
	dir := t.TempDir()
	// transport importing store = violation
	writeFixture(t, dir, "user/transport/handler.go", `package transport

import "social-network/internal/user/store"

var _ = store.New
`)

	g := &BoundariesGate{InternalDir: dir}
	result := g.runAST("what", "why")
	if result.Status != "FAIL" {
		t.Errorf("expected FAIL for forbidden import, got %s: %s", result.Status, result.Message)
	}
	if !strings.Contains(result.Message, "/store") {
		t.Errorf("expected message to mention /store, got: %s", result.Message)
	}
}

func TestBoundariesGate_CleanImports(t *testing.T) {
	dir := t.TempDir()
	writeFixture(t, dir, "user/transport/handler.go", `package transport

import "net/http"

var _ = http.StatusOK
`)

	g := &BoundariesGate{InternalDir: dir}
	result := g.runAST("what", "why")
	if result.Status != "PASS" {
		t.Errorf("expected PASS for clean imports, got %s: %s", result.Status, result.Message)
	}
}

func TestBoundariesGate_PrefixSubstringNoFalsePositive(t *testing.T) {
	dir := t.TempDir()
	writeFixture(t, dir, "user/transport/handler.go", `package transport

import "social-network/internal/storecontracts"

var _ = storecontracts.Version
`)

	g := &BoundariesGate{InternalDir: dir}
	result := g.runAST("what", "why")
	if result.Status != "PASS" {
		t.Errorf("expected PASS for importing storecontracts, got %s: %s", result.Status, result.Message)
	}
}

func TestBoundariesGate_Run(t *testing.T) {
	oldExec := ExecCommand
	oldLook := lookPath
	defer func() {
		ExecCommand = oldExec
		lookPath = oldLook
	}()
	ExecCommand = mockExecCommand

	// 1. Tool available, PASS
	lookPath = func(name string) (string, error) { return name, nil }
	t.Setenv("MOCK_FAIL", "0")
	g := &BoundariesGate{}
	res := g.Run()
	if res.Status != "PASS" {
		t.Errorf("expected tool PASS, got: %s (%s)", res.Status, res.Message)
	}

	// 2. Tool available, FAIL
	t.Setenv("MOCK_FAIL", "1")
	res = g.Run()
	if res.Status != "FAIL" {
		t.Errorf("expected tool FAIL, got: %s", res.Status)
	}

	// 3. Tool missing, AST Fallback PASS
	lookPath = func(name string) (string, error) { return "", errors.New("missing") }
	t.Setenv("MOCK_FAIL", "0")
	dir := t.TempDir()
	g.InternalDir = dir
	res = g.Run()
	if res.Status != "PASS" {
		t.Errorf("expected fallback PASS, got: %s (%s)", res.Status, res.Message)
	}
}

// TestBoundariesGate_Parity_PrimaryAndFallback pins that a root file importing
// its own slice's transport is flagged by BOTH execution paths of the gate:
// the golangci-lint/depguard primary (mocked here — the real depguard config
// is exercised by the live `golangci-lint run --enable-only=depguard` probes)
// and the AST fallback.
func TestBoundariesGate_Parity_PrimaryAndFallback(t *testing.T) {
	oldExec := ExecCommand
	oldLook := lookPath
	defer func() {
		ExecCommand = oldExec
		lookPath = oldLook
	}()
	ExecCommand = mockExecCommand

	dir := t.TempDir()
	writeFixture(t, dir, "user/user.go", `package user

import "social-network/internal/user/transport"

var _ = transport.New
`)

	g := &BoundariesGate{InternalDir: dir}

	// Primary path: golangci-lint available and reporting a depguard
	// violation (MOCK_FAIL=1 makes the fake golangci-lint exit non-zero with
	// a "depguard violation: ..." line, mirroring the live D5 probes).
	lookPath = func(name string) (string, error) { return name, nil }
	t.Setenv("MOCK_FAIL", "1")
	primary := g.Run()
	if primary.Status != "FAIL" {
		t.Errorf("expected FAIL on primary path, got: %s (%s)", primary.Status, primary.Message)
	}
	if !strings.Contains(primary.Message, "depguard violation") {
		t.Errorf("expected primary message to carry depguard violation output, got: %s", primary.Message)
	}

	// Fallback path: golangci-lint missing -> the AST scan must flag the same
	// fixture with the same rule.
	lookPath = func(name string) (string, error) { return "", errors.New("missing") }
	fallback := g.Run()
	if fallback.Status != "FAIL" {
		t.Errorf("expected FAIL on fallback path, got: %s (%s)", fallback.Status, fallback.Message)
	}
	if !strings.Contains(fallback.Message, "imports social-network/internal/user/transport") {
		t.Errorf("expected fallback message to contain the violation, got: %s", fallback.Message)
	}
	if !strings.Contains(fallback.Message, "AST boundary import violations") {
		t.Errorf("expected fallback message to be AST-verified, got: %s", fallback.Message)
	}
}

// TestBoundariesGate_HelpersSubdirCaught pins the deny-by-default coverage
// fix: violations inside support sub-packages of a slice (e.g. helpers/),
// which the old walker bypassed, must now be caught.
func TestBoundariesGate_HelpersSubdirCaught(t *testing.T) {
	dir := t.TempDir()
	writeFixture(t, dir, "user/helpers/mapper.go", `package helpers

import "social-network/internal/user/store"

var _ = store.New
`)

	g := &BoundariesGate{InternalDir: dir}
	res := g.runAST("what", "why")
	if res.Status != "FAIL" {
		t.Fatalf("expected FAIL for violation in support sub-package, got: %s (%s)", res.Status, res.Message)
	}
	if !strings.Contains(res.Message, "helpers/mapper.go") {
		t.Errorf("expected message to name the helpers file, got: %s", res.Message)
	}
}

// TestBoundariesGate_TestFilesExcluded pins the unified test-file policy:
// *_test.go files are skipped by the AST fallback exactly like depguard skips
// them via `run.tests: false` (.golangci.yml), so violations that exist only
// in test files neither fail the gate nor get reported.
func TestBoundariesGate_TestFilesExcluded(t *testing.T) {
	dir := t.TempDir()
	writeFixture(t, dir, "user/user_test.go", `package user

import "social-network/internal/user/store"

var _ = store.New
`)
	writeFixture(t, dir, "user/transport/leaky_test.go", `package transport

import "social-network/internal/user/store"

var _ = store.New
`)

	g := &BoundariesGate{InternalDir: dir}
	res := g.runAST("what", "why")
	if res.Status != "PASS" {
		t.Errorf("expected PASS with violations only in _test.go files, got: %s (%s)", res.Status, res.Message)
	}
	if strings.Contains(res.Message, "_test.go") {
		t.Errorf("expected no _test.go violations reported, got: %s", res.Message)
	}
}

// TestBoundariesGate_ParseErrorWarned pins that unparseable files do not fail
// the gate but are surfaced as `| warnings: ...` annotations in the message.
func TestBoundariesGate_ParseErrorWarned(t *testing.T) {
	dir := t.TempDir()
	writeFixture(t, dir, "user/helpers/broken.go", "this is not valid go syntax")

	g := &BoundariesGate{InternalDir: dir}
	res := g.runAST("what", "why")
	if res.Status != "PASS" {
		t.Fatalf("expected PASS (parse errors must not fail the gate), got: %s (%s)", res.Status, res.Message)
	}
	if !strings.Contains(res.Message, "warnings:") {
		t.Errorf("expected warnings annotation in message, got: %s", res.Message)
	}
	if !strings.Contains(res.Message, "broken.go") {
		t.Errorf("expected warning to name the unparseable file, got: %s", res.Message)
	}
}

// TestBoundariesGate_CrossSliceCommandsStore pins the cross-slice edge of the
// D5 matrix: a commands file importing ANOTHER slice's store is a violation.
func TestBoundariesGate_CrossSliceCommandsStore(t *testing.T) {
	dir := t.TempDir()
	writeFixture(t, dir, "follow/commands/follow_user.go", `package commands

import "social-network/internal/user/store"

var _ = store.New
`)

	g := &BoundariesGate{InternalDir: dir}
	res := g.runAST("what", "why")
	if res.Status != "FAIL" {
		t.Fatalf("expected FAIL for cross-slice commands -> store import, got: %s (%s)", res.Status, res.Message)
	}
	if !strings.Contains(res.Message, "imports social-network/internal/user/store") {
		t.Errorf("expected message to mention cross-slice store import, got: %s", res.Message)
	}
}

func TestBoundariesGate_RootScan(t *testing.T) {
	dir := t.TempDir()

	// Create root file importing /store (D5 violation)
	writeFixture(t, dir, "user/user.go", `package user
import "social-network/internal/user/store"
var _ = store.New
`)

	g := &BoundariesGate{InternalDir: dir}
	res := g.runAST("what", "why")
	if res.Status != "FAIL" {
		t.Errorf("expected FAIL for root file importing store, got: %s", res.Status)
	}
	if !strings.Contains(res.Message, "imports social-network/internal/user/store") {
		t.Errorf("expected message to mention root file violation, got: %s", res.Message)
	}
}

func TestBoundariesAndDAGEdgeCases(t *testing.T) {
	// scanFeatureDir with a nonexistent directory surfaces a walk error as a
	// violation instead of silently passing unscanned code.
	res, _ := scanFeatureDir("/nonexistent", "")
	if len(res) != 1 || !strings.Contains(res[0], "walk error in /nonexistent") {
		t.Errorf("expected a single walk error violation, got: %v", res)
	}

	// scanFeatureDir with a subdir, non-go, and bad go syntax file: no
	// violations, but the unparseable file is surfaced as a warning.
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "subdir"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "README.txt"), []byte("text"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "bad.go"), []byte("invalid go syntax"), 0o600); err != nil {
		t.Fatal(err)
	}
	violations, warnings := scanFeatureDir(dir, "")
	if len(violations) != 0 {
		t.Errorf("expected 0 violations, got: %v", violations)
	}
	if len(warnings) != 1 || !strings.Contains(warnings[0], "bad.go") {
		t.Errorf("expected exactly one warning naming bad.go, got: %v", warnings)
	}
}
