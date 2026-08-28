package gates

import (
	"os"
	"path/filepath"
	"testing"
)

func TestIsFeatureSlice(t *testing.T) {
	tempDir := t.TempDir()

	// 1. A known feature slice (allowlist in knownFeatures) with no marker.
	//    Should return true.
	userDir := filepath.Join(tempDir, "user")
	if err := os.Mkdir(userDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if !isFeatureSlice(tempDir, "user") {
		t.Errorf("expected isFeatureSlice to return true for user (allowlisted known feature)")
	}

	// 2. An unknown directory (not in knownFeatures) with no marker. Should
	//    return false — unknown dirs are skipped by slice-scoped gates.
	appDir := filepath.Join(tempDir, "app")
	if err := os.Mkdir(appDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if isFeatureSlice(tempDir, "app") {
		t.Errorf("expected isFeatureSlice to return false for app (unknown dir, not allowlisted)")
	}

	// 3. An unknown directory (e.g. app) WITH a .feature-slice marker. Should
	//    return true (marker opts the dir into slice treatment).
	markerFile := filepath.Join(appDir, ".feature-slice")
	if err := os.WriteFile(markerFile, []byte(""), 0o600); err != nil {
		t.Fatal(err)
	}
	if !isFeatureSlice(tempDir, "app") {
		t.Errorf("expected isFeatureSlice to return true for app when .feature-slice marker exists")
	}

	// 4. Non-existent directory. Should return false.
	if isFeatureSlice(tempDir, "nonexistent") {
		t.Errorf("expected isFeatureSlice to return false for nonexistent directory")
	}
}

func TestIsFeatureSliceAllowlist(t *testing.T) {
	tempDir := t.TempDir()

	// An unknown dir (mocks) with slice-like structure is NOT a feature slice.
	mocksDir := filepath.Join(tempDir, "mocks")
	for _, sub := range []string{"commands", "queries", "transport", "store"} {
		if err := os.MkdirAll(filepath.Join(mocksDir, sub), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if isFeatureSlice(tempDir, "mocks") {
		t.Errorf("expected isFeatureSlice to return false for unknown dir mocks")
	}

	// A known feature name that exists as a FILE (not a dir) is not a slice.
	notDir := filepath.Join(tempDir, "follow")
	if err := os.WriteFile(notDir, []byte("not a dir"), 0o600); err != nil {
		t.Fatal(err)
	}
	if isFeatureSlice(tempDir, "follow") {
		t.Errorf("expected isFeatureSlice to return false for file named follow")
	}
}

func TestIsFeatureSlice_AllKnownFeatures(t *testing.T) {
	tempDir := t.TempDir()
	for name := range knownFeatures {
		if err := os.Mkdir(filepath.Join(tempDir, name), 0o700); err != nil {
			t.Fatal(err)
		}
		if !isFeatureSlice(tempDir, name) {
			t.Errorf("expected isFeatureSlice to return true for known feature %q", name)
		}
	}
}
