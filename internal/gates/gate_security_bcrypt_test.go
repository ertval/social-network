package gates

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSecurityGate_BcryptLowCost(t *testing.T) {
	dir := t.TempDir()
	code := `package auth

import "golang.org/x/crypto/bcrypt"

func hash(pw []byte) ([]byte, error) {
	return bcrypt.GenerateFromPassword(pw, 10)
}
`
	if err := os.WriteFile(filepath.Join(dir, "auth.go"), []byte(code), 0o600); err != nil {
		t.Fatal(err)
	}

	g := &SecurityGate{InternalDir: dir}
	errs, _ := g.runASTChecks()
	if len(errs) == 0 {
		t.Error("expected bcrypt cost violation, got none")
	}
}

func TestSecurityGate_BcryptOKCost(t *testing.T) {
	dir := t.TempDir()
	code := `package auth

import "golang.org/x/crypto/bcrypt"

func hash(pw []byte) ([]byte, error) {
	return bcrypt.GenerateFromPassword(pw, 14)
}
`
	if err := os.WriteFile(filepath.Join(dir, "auth.go"), []byte(code), 0o600); err != nil {
		t.Fatal(err)
	}

	g := &SecurityGate{InternalDir: dir}
	errs, _ := g.runASTChecks()
	if len(errs) != 0 {
		t.Errorf("expected no violations for cost 14, got: %v", errs)
	}
}

func TestSecurityGate_BcryptCostResolution(t *testing.T) {
	// Test constants and variables cost resolving
	dir := t.TempDir()
	code := `package auth
import "golang.org/x/crypto/bcrypt"
const GoodCost = 13
const BadCost = 10
var LowCost = 9
const DefaultCostVal = bcrypt.DefaultCost
const MinCostVal = bcrypt.MinCost

func hash1(pw []byte) {
	bcrypt.GenerateFromPassword(pw, GoodCost)
}
func hash2(pw []byte) {
	bcrypt.GenerateFromPassword(pw, BadCost)
}
func hash3(pw []byte) {
	bcrypt.GenerateFromPassword(pw, LowCost)
}
func hash4(pw []byte) {
	bcrypt.GenerateFromPassword(pw, DefaultCostVal)
}
func hash5(pw []byte) {
	bcrypt.GenerateFromPassword(pw, MinCostVal)
}
func hash6(pw []byte) {
	bcrypt.GenerateFromPassword(pw, bcrypt.DefaultCost)
}
`
	if err := os.WriteFile(filepath.Join(dir, "auth.go"), []byte(code), 0o600); err != nil {
		t.Fatal(err)
	}

	g := &SecurityGate{InternalDir: dir}
	errs, _ := g.runASTChecks()
	// Should flag: hash2 (BadCost=10), hash3 (LowCost=9), hash4 (DefaultCostVal=bcrypt.DefaultCost=10), hash5 (MinCostVal=bcrypt.MinCost=4), hash6 (bcrypt.DefaultCost=10)
	if len(errs) != 5 {
		t.Errorf("expected 5 bcrypt violations, got %d: %v", len(errs), errs)
	}
}

func TestSecurityGate_BcryptAliasedImport(t *testing.T) {
	dir := t.TempDir()
	code := `package auth

import mybcrypt "golang.org/x/crypto/bcrypt"

func hash(pw []byte) ([]byte, error) {
	return mybcrypt.GenerateFromPassword(pw, mybcrypt.DefaultCost)
}
`
	if err := os.WriteFile(filepath.Join(dir, "auth.go"), []byte(code), 0o600); err != nil {
		t.Fatal(err)
	}

	g := &SecurityGate{InternalDir: dir}
	errs, _ := g.runASTChecks()
	if len(errs) == 0 {
		t.Error("expected aliased bcrypt.DefaultCost violation, got none")
	}
}
