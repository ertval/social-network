package gates

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSecurityGate_Run(t *testing.T) {
	oldExec := ExecCommand
	oldLook := lookPath
	defer func() {
		ExecCommand = oldExec
		lookPath = oldLook
	}()
	ExecCommand = mockExecCommand
	t.Chdir("../..") // prod mode (no InternalDir) checks real repo files

	g := &SecurityGate{}

	// 1. Tool available, PASS
	lookPath = func(name string) (string, error) { return name, nil }
	t.Setenv("MOCK_FAIL", "0")
	res := g.Run()
	if res.Status != "PASS" {
		t.Errorf("expected security tool PASS, got: %s (%s)", res.Status, res.Message)
	}

	// 2. Tool available, FAIL
	t.Setenv("MOCK_FAIL", "1")
	res = g.Run()
	if res.Status != "FAIL" {
		t.Errorf("expected security tool FAIL, got: %s", res.Status)
	}
}

func TestSecurityGate_EdgeCases(t *testing.T) {
	dir := t.TempDir()
	code := `package edge
import "os"
import "golang.org/x/crypto/bcrypt"
import "fmt"
type Dummy struct{}
const CostString = "ten"
const CostFloat = 12.34
const CostChain = GoodCost
const GoodCost = 14

func getCost() int { return 12 }

func test() {
	// unresolved cost
	_ = bcrypt.GenerateFromPassword(nil, getCost())
	
	// float cost
	_ = bcrypt.GenerateFromPassword(nil, CostFloat)
	
	// string cost
	_ = bcrypt.GenerateFromPassword(nil, CostString)
	
	// chain cost
	_ = bcrypt.GenerateFromPassword(nil, CostChain)
	
	// assignment not func lit
	CheckOrigin = nil
	
	// assignment to other field
	otherField = func() {}

	// isCheckOrigin default case: dereference assignment
	*CheckOrigin = nil

	// checkSQLConcat: not fmt Sprintf
	log.Printf("SELECT")

	// checkSQLConcat: Sprintf with no args
	fmt.Sprintf()

	// checkSQLConcat: Sprintf with non-basic-lit first arg
	fmt.Sprintf(CostString)
}
`
	if err := os.WriteFile(filepath.Join(dir, "edge.go"), []byte(code), 0o600); err != nil {
		t.Fatal(err)
	}

	g := &SecurityGate{InternalDir: dir}
	_, _ = g.runASTChecks()
}

func TestSecurityGate_HasThirdPartyVulns(t *testing.T) {
	tests := []struct {
		name   string
		output string
		want   bool
	}{
		{"no vulnerabilities", "", false},
		{"standard library only", "Vulnerability #1: Standard library", false},
		{"third party found", "Vulnerability #1: some-lib@v1.0.0", true},
		{"multiple with stdlib", "Vulnerability #1: Standard library\nVulnerability #2: third-party-lib", true},
		{"third party found (different format)", "Vulnerability #1: golang.org/x/crypto", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := hasThirdPartyVulns(tt.output)
			if got != tt.want {
				t.Errorf("hasThirdPartyVulns() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestSecurityGate_RunProdPath(t *testing.T) {
	oldExec := ExecCommand
	oldLook := lookPath
	defer func() {
		ExecCommand = oldExec
		lookPath = oldLook
	}()
	ExecCommand = mockExecCommand
	lookPath = func(name string) (string, error) { return "", os.ErrNotExist }
	t.Chdir("../..") // prod mode (no InternalDir) checks real repo files

	g := &SecurityGate{}
	t.Setenv("MOCK_FAIL", "0")

	res := g.Run()
	if res.Status != "SKIP" {
		t.Errorf("expected SKIP with all security tools missing, got: %s (%s)", res.Status, res.Message)
	}
	if !strings.Contains(res.Message, "security tools not found") {
		t.Errorf("expected 'security tools not found' message, got: %s", res.Message)
	}
	if strings.Contains(res.Message, "status: OK") {
		t.Errorf("missing tools must never yield a PASS, got: %s", res.Message)
	}
}

func TestSecurityGate_RunProdPath_WithTools(t *testing.T) {
	oldExec := ExecCommand
	oldLook := lookPath
	defer func() {
		ExecCommand = oldExec
		lookPath = oldLook
	}()
	ExecCommand = mockExecCommand
	lookPath = func(name string) (string, error) { return name, nil }
	t.Chdir("../..") // prod mode (no InternalDir) checks real repo files

	g := &SecurityGate{}
	t.Setenv("MOCK_FAIL", "0")

	res := g.Run()
	if res.Status != "PASS" {
		t.Errorf("expected PASS with tools, got: %s (%s)", res.Status, res.Message)
	}
	if !strings.Contains(res.Message, "gosec + govulncheck + AST") {
		t.Errorf("expected all tools in message, got: %s", res.Message)
	}
}

func TestSecurityGate_ParseErrorIsReported(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "broken.go"), []byte("package repo\nfunc broken( {"), 0o600); err != nil {
		t.Fatal(err)
	}

	g := &SecurityGate{InternalDir: dir}
	errs, _ := g.runASTChecks()
	found := false
	for _, e := range errs {
		if strings.Contains(e, "unparseable source file") {
			found = true
		}
	}
	if !found {
		t.Errorf("expected unparseable-file error, got: %v", errs)
	}
}
