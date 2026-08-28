package gates

import (
	"os"
	"path/filepath"
	"strings"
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

func TestSecurityGate_SQLConcat(t *testing.T) {
	dir := t.TempDir()
	code := `package repo

import "fmt"

func query(id string) string {
	return fmt.Sprintf("SELECT id FROM users WHERE id = %s", id)
}
`
	if err := os.WriteFile(filepath.Join(dir, "repo.go"), []byte(code), 0o600); err != nil {
		t.Fatal(err)
	}

	g := &SecurityGate{InternalDir: dir}
	errs, _ := g.runASTChecks()
	if len(errs) == 0 {
		t.Error("expected SQL injection warning, got none")
	}
}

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

func TestSecurityGate_CheckOrigin(t *testing.T) {
	dir := t.TempDir()
	code := `package ws
import "github.com/gorilla/websocket"
var upgrader = websocket.Upgrader{
	CheckOrigin: func(r *http.Request) bool {
		return true
	},
}
`
	if err := os.WriteFile(filepath.Join(dir, "ws.go"), []byte(code), 0o600); err != nil {
		t.Fatal(err)
	}

	g := &SecurityGate{InternalDir: dir}
	errs, _ := g.runASTChecks()
	if len(errs) == 0 {
		t.Error("expected WebSocket CheckOrigin violation, got none")
	}
	if !strings.Contains(errs[0], "WebSocket CheckOrigin returns true unconditionally") {
		t.Errorf("expected message to mention CheckOrigin, got: %s", errs[0])
	}
}

func TestSecurityGate_CheckOriginAssignmentAndDecl(t *testing.T) {
	dir := t.TempDir()
	code := `package ws
func init() {
	upgrader.CheckOrigin = func(r *http.Request) bool {
		return true
	}
}
func myCheckOrigin(r *http.Request) bool {
	return true
}
`
	if err := os.WriteFile(filepath.Join(dir, "ws.go"), []byte(code), 0o600); err != nil {
		t.Fatal(err)
	}

	g := &SecurityGate{InternalDir: dir}
	errs, _ := g.runASTChecks()
	if len(errs) < 2 {
		t.Errorf("expected at least 2 WebSocket CheckOrigin violations (assignment + func decl), got %d: %v", len(errs), errs)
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

func TestSecurityGate_SQLBinaryConcat(t *testing.T) {
	dir := t.TempDir()
	code := `package repo

type db struct{}

func (d *db) Exec(query string, args ...any) {}

func query(input string, d *db) {
	d.Exec("SELECT * FROM users WHERE name = '" + input + "'")
}
`
	if err := os.WriteFile(filepath.Join(dir, "repo.go"), []byte(code), 0o600); err != nil {
		t.Fatal(err)
	}

	g := &SecurityGate{InternalDir: dir}
	errs, _ := g.runASTChecks()
	if len(errs) == 0 {
		t.Error("expected SQL `+` concat violation, got none")
	}
	if len(errs) > 0 && !strings.Contains(errs[0], "string concatenation into Exec query") {
		t.Errorf("unexpected message: %v", errs)
	}
}

func TestSecurityGate_SQLConcatAllowlistedBuilder(t *testing.T) {
	dir := t.TempDir()
	code := `package repo

type db struct{}

func (d *db) QueryRow(query string, args ...any) {}

var whereClause = "name = ? AND id = ?"

func list(d *db) {
	d.QueryRow("SELECT id FROM users WHERE "+whereClause)
}
`
	if err := os.WriteFile(filepath.Join(dir, "repo.go"), []byte(code), 0o600); err != nil {
		t.Fatal(err)
	}

	g := &SecurityGate{InternalDir: dir}
	errs, warns := g.runASTChecks()
	if len(errs) != 0 {
		t.Errorf("allowlisted ?-placeholder builder must not fail, got: %v", errs)
	}
	if len(warns) == 0 || !strings.Contains(warns[0], "allowlisted") {
		t.Errorf("expected allowlist warning, got: %v", warns)
	}
}

func TestSecurityGate_OrderByWithoutSanitizer(t *testing.T) {
	dir := t.TempDir()
	code := `package repo

type db struct{}

func (d *db) QueryRow(query string, args ...any) {}

func list(sortCol string, d *db) {
	d.QueryRow("SELECT id FROM topics ORDER BY " + sortCol)
}
`
	if err := os.WriteFile(filepath.Join(dir, "repo.go"), []byte(code), 0o600); err != nil {
		t.Fatal(err)
	}

	g := &SecurityGate{InternalDir: dir}
	errs, _ := g.runASTChecks()
	found := false
	for _, e := range errs {
		if strings.Contains(e, "ORDER BY interpolation must use the sanitizeOrder") {
			found = true
		}
	}
	if !found {
		t.Errorf("expected ORDER BY whitelist violation, got: %v", errs)
	}
}

func TestSecurityGate_NestedCheckOriginReturnTrue(t *testing.T) {
	dir := t.TempDir()
	code := `package ws

func checkOrigin(r *http.Request) bool {
	if r.Host == "evil" {
		return true
	}
	return false
}
`
	if err := os.WriteFile(filepath.Join(dir, "ws.go"), []byte(code), 0o600); err != nil {
		t.Fatal(err)
	}

	g := &SecurityGate{InternalDir: dir}
	errs, _ := g.runASTChecks()
	if len(errs) == 0 {
		t.Error("expected nested CheckOrigin return true violation, got none")
	}
}

func TestSecurityGate_CheckOriginNil(t *testing.T) {
	dir := t.TempDir()
	code := `package ws

var upgrader = websocket.Upgrader{
	CheckOrigin: nil,
}
`
	if err := os.WriteFile(filepath.Join(dir, "ws.go"), []byte(code), 0o600); err != nil {
		t.Fatal(err)
	}

	g := &SecurityGate{InternalDir: dir}
	errs, _ := g.runASTChecks()
	if len(errs) == 0 || !strings.Contains(errs[0], "CheckOrigin is nil") {
		t.Errorf("expected CheckOrigin nil violation, got: %v", errs)
	}
}

func TestSecurityGate_EmptyOriginAllowlistWarns(t *testing.T) {
	dir := t.TempDir()
	code := `package ws

func checkOrigin(origin string) bool {
	if origin == "" {
		return true
	}
	return false
}
`
	sub := filepath.Join(dir, "core", "server")
	if err := os.MkdirAll(sub, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sub, "ws.go"), []byte(code), 0o600); err != nil {
		t.Fatal(err)
	}

	g := &SecurityGate{InternalDir: dir}
	errs, warns := g.runASTChecks()
	for _, e := range errs {
		if strings.Contains(e, "returns true unconditionally") && strings.Contains(e, filepath.Join("core", "server", "ws.go")) {
			t.Errorf("allowlisted empty-origin branch must not fail: %v", errs)
		}
	}
	found := false
	for _, w := range warns {
		if strings.Contains(w, "allows empty origin") {
			found = true
		}
	}
	if !found {
		t.Errorf("expected empty-origin allowlist warning, got errs=%v warns=%v", errs, warns)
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

func TestSecurityGate_WSConstantsDrift(t *testing.T) {
	dir := t.TempDir()
	sub := filepath.Join(dir, "core", "realtime")
	if err := os.MkdirAll(sub, 0o700); err != nil {
		t.Fatal(err)
	}
	code := `package realtime

import "time"

const (
	writeWait      = 10 * time.Second
	pongWait       = 60 * time.Second
	pingPeriod     = (60 * 9) / 10 * time.Second
	maxMessageSize = 4096
)
`
	if err := os.WriteFile(filepath.Join(sub, "client.go"), []byte(code), 0o600); err != nil {
		t.Fatal(err)
	}

	g := &SecurityGate{InternalDir: dir}
	errs := g.checkWSConstants()
	found := false
	for _, e := range errs {
		if strings.Contains(e, "maxMessageSize must be 512KB") {
			found = true
		}
	}
	if !found {
		t.Errorf("expected maxMessageSize drift violation, got: %v", errs)
	}
}

func TestSecurityGate_CookieFlagsDrift(t *testing.T) {
	dir := t.TempDir()
	sub := filepath.Join(dir, "core", "middleware")
	if err := os.MkdirAll(sub, 0o700); err != nil {
		t.Fatal(err)
	}
	code := `package middleware

type options struct {
	Secure   bool
	HttpOnly bool
	SameSite string
}

func newOpts() options {
	return options{
		Secure:   false,
		HttpOnly: true,
		SameSite: "Lax",
	}
}
`
	if err := os.WriteFile(filepath.Join(sub, "cookie.go"), []byte(code), 0o600); err != nil {
		t.Fatal(err)
	}

	g := &SecurityGate{InternalDir: dir}
	errs := g.checkCookieFlags()
	found := false
	for _, e := range errs {
		if strings.Contains(e, "hardcodes Secure: false") {
			found = true
		}
	}
	if !found {
		t.Errorf("expected Secure: false violation, got: %v", errs)
	}
}

func TestSecurityGate_CookieFlagsMissingHttpOnly(t *testing.T) {
	dir := t.TempDir()
	sub := filepath.Join(dir, "core", "middleware")
	if err := os.MkdirAll(sub, 0o700); err != nil {
		t.Fatal(err)
	}
	code := `package middleware

type options struct {
	Secure   bool
	SameSite string
}

func newOpts() options {
	return options{
		Secure:   true,
		SameSite: "Lax",
	}
}
`
	if err := os.WriteFile(filepath.Join(sub, "cookie.go"), []byte(code), 0o600); err != nil {
		t.Fatal(err)
	}

	g := &SecurityGate{InternalDir: dir}
	errs := g.checkCookieFlags()
	found := false
	for _, e := range errs {
		if strings.Contains(e, "never sets HttpOnly") {
			found = true
		}
	}
	if !found {
		t.Errorf("expected missing HttpOnly violation, got: %v", errs)
	}
}

func TestSecurityGate_MIMEDetectionMissing(t *testing.T) {
	dir := t.TempDir()
	sub := filepath.Join(dir, "pkg", "imgutil")
	if err := os.MkdirAll(sub, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sub, "detect.go"), []byte("package imgutil\n\nfunc sniff(b []byte) string { return \"\" }\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	g := &SecurityGate{InternalDir: dir}
	errs := g.checkDetectContentType()
	if len(errs) == 0 || !strings.Contains(errs[0], "no http.DetectContentType usage found") {
		t.Errorf("expected missing MIME detection violation, got: %v", errs)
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
