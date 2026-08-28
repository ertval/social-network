package gates

import (
	"os"
	"path/filepath"
)

// knownFeatures is the allowlist of vertical slice feature packages under
// internal/. A directory under internal/ counts as a feature slice only if it
// is listed here OR it carries an explicit `.feature-slice` marker file
// (opt-in for new slices). Every other directory is skipped by slice-scoped
// gates entirely — the old deny-list default-true behaviour is gone
// (TODO(S6-SD-35): allowlist + marker gating, gates strict audit remediation).
var knownFeatures = map[string]bool{
	"user": true, "follow": true, "topic": true, "comment": true,
	"group": true, "event": true, "chat": true, "oauth": true,
}

// featureMarker opts a directory into being treated as a feature slice even
// when it is not in knownFeatures. Marking an incomplete slice is an explicit
// opt-in to completeness enforcement: a marked-but-incomplete slice FAILs the
// layout gate instead of being pinned as a warning.
const featureMarker = ".feature-slice"

// wsFeatures are the features expected to expose a websocket transport
// (transport/ws.go). Any other feature carrying a ws.go fails the layout gate.
var wsFeatures = map[string]bool{
	"chat": true, "group": true,
}

// isFeatureSlice checks if a directory under internalDir is a feature slice.
// It matches if the directory contains a `.feature-slice` marker file,
// OR if it is a known feature slice (allowlist in knownFeatures).
// Unknown directories are NOT feature slices and gates skip them entirely.
func isFeatureSlice(internalDir, name string) bool {
	// Marker file takes precedence: explicit opt-in to slice treatment.
	marker := filepath.Join(internalDir, name, featureMarker)
	if _, err := os.Stat(marker); err == nil {
		return true
	}

	// Allowlist: only known features, and only when actually a directory.
	if !knownFeatures[name] {
		return false
	}
	info, err := os.Stat(filepath.Join(internalDir, name))
	return err == nil && info.IsDir()
}

// skipDirs are directories under internal/ that are not feature slices.
// Superseded for slice classification by the knownFeatures allowlist above;
// retained only because the DAG gate filters non-feature dependencies with it
// while building the feature dependency graph (gate_dag.go).
var skipDirs = map[string]bool{
	"core": true, "platform": true, "pkg": true, "config": true,
	"bootstrap": true, "domain": true, "infra": true, "app": true,
	"gates": true, "storecontracts": true,
}

// NewDirs lists all the target new codebase directories.
var NewDirs = []string{
	"internal/user", "internal/follow", "internal/topic", "internal/comment",
	"internal/group", "internal/event", "internal/chat",
	"internal/oauth", "internal/core", "internal/platform", "internal/bootstrap",
	"internal/config", "internal/gates", "cmd/gates", "cmd/server",
}

// NewPkgs lists all the target Go packages for the new codebase.
var NewPkgs = []string{
	"social-network/internal/user", "social-network/internal/follow", "social-network/internal/topic", "social-network/internal/comment",
	"social-network/internal/group", "social-network/internal/event", "social-network/internal/chat",
	"social-network/internal/oauth", "social-network/internal/core", "social-network/internal/platform", "social-network/internal/bootstrap",
	"social-network/internal/config", "social-network/internal/gates", "social-network/cmd/gates", "social-network/cmd/server",
}
