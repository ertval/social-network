package gates

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func (g *StackGate) checkFrontend(rootDir string) (string, bool, error) {
	var frontendDir string
	if g.FrontendDir != "" {
		frontendDir = filepath.Join(rootDir, g.FrontendDir)
	} else {
		if _, err := os.Stat(filepath.Join(rootDir, "frontend-next")); err == nil {
			frontendDir = filepath.Join(rootDir, "frontend-next")
		} else {
			frontendDir = filepath.Join(rootDir, "frontend")
		}
	}

	pkgJSONPath := filepath.Join(frontendDir, "package.json")
	if _, err := os.Stat(pkgJSONPath); os.IsNotExist(err) {
		// An unscaffolded frontend is a SKIP, not a silent PASS: the gate must
		// not claim to have verified a stack that is not there.
		return "frontend is not scaffolded yet", true, nil
	}

	// #nosec G304
	pkgData, err := os.ReadFile(pkgJSONPath)
	if err != nil {
		return "", false, fmt.Errorf("cannot read frontend package.json: %w", err)
	}

	var pkg pkgJSON
	if err := json.Unmarshal(pkgData, &pkg); err != nil {
		return "", false, fmt.Errorf("cannot parse frontend package.json: %w", err)
	}

	var feErrors []string
	if !hasDependency(pkg, "next") {
		feErrors = append(feErrors, "Next.js dependency missing in frontend package.json")
	}

	// Check Bun lockfile: it must exist AND be non-empty (a 0-byte lockfile
	// would silently pass otherwise).
	nonEmptyLock, emptyLock := "", ""
	for _, name := range []string{"bun.lockb", "bun.lock"} {
		info, statErr := os.Stat(filepath.Join(frontendDir, name))
		if statErr != nil {
			continue
		}
		if info.Size() > 0 {
			nonEmptyLock = name
			break
		}
		if emptyLock == "" {
			emptyLock = name
		}
	}
	switch {
	case nonEmptyLock != "":
		// lockfile verified
	case emptyLock != "":
		feErrors = append(feErrors, fmt.Sprintf("Bun lockfile %s is empty (0 bytes)", emptyLock))
	default:
		feErrors = append(feErrors, "Bun lockfile (bun.lockb or bun.lock) not found in frontend directory")
	}

	if len(feErrors) > 0 {
		return "", false, fmt.Errorf("%s", strings.Join(feErrors, "; "))
	}

	return "Next.js/Bun verified", false, nil
}

func hasDependency(pkg pkgJSON, dep string) bool {
	if pkg.Dependencies != nil {
		if _, ok := pkg.Dependencies[dep]; ok {
			return true
		}
	}
	if pkg.DevDependencies != nil {
		if _, ok := pkg.DevDependencies[dep]; ok {
			return true
		}
	}
	return false
}

func (g *StackGate) checkPlatform(rootDir string) (string, error) {
	platformDir := filepath.Join(rootDir, "internal", "platform")
	info, err := os.Stat(platformDir)
	if err != nil {
		if os.IsNotExist(err) {
			return "", errors.New("missing internal/platform directory")
		}
		return "", fmt.Errorf("cannot stat internal/platform: %w", err)
	}
	if !info.IsDir() {
		return "", errors.New("internal/platform is not a directory")
	}

	for _, sub := range requiredPlatformSubdirs {
		subInfo, statErr := os.Stat(filepath.Join(platformDir, sub))
		if statErr != nil {
			if os.IsNotExist(statErr) {
				return "", fmt.Errorf("missing internal/platform/%s directory", sub)
			}
			return "", fmt.Errorf("cannot stat internal/platform/%s: %w", sub, statErr)
		}
		if !subInfo.IsDir() {
			return "", fmt.Errorf("internal/platform/%s is not a directory", sub)
		}
	}

	return fmt.Sprintf("platform interface ready (%s)", strings.Join(requiredPlatformSubdirs, ", ")), nil
}
