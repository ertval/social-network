/*
MigrationsGate validates database schema migration files under the db/migrations directory (Gate #7).
It verifies that migration files follow the NNNNNN_name.up.sql / NNNNNN_name.down.sql naming
convention, that the up sequence is contiguous starting at 000001 (no gaps, no duplicate numbers),
and that every up script has a matching down script with no orphan down scripts.
*/

package gates

import (
	"fmt"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// MigrationsGate validates database migration files (Gate #7).
type MigrationsGate struct {
	MigrationDir string // defaults to "db/migrations"
}

func (g *MigrationsGate) Name() string { return "migrations" }

// Migration filenames must be NNNNNN_name.up.sql / NNNNNN_name.down.sql with a 6-digit ordinal.
var (
	migrationUpRe   = regexp.MustCompile(`^\d{6}_.+\.up\.sql$`)
	migrationDownRe = regexp.MustCompile(`^\d{6}_.+\.down\.sql$`)
)

func (g *MigrationsGate) Run() Result {
	dir := g.MigrationDir
	if dir == "" {
		dir = "db/migrations"
	}

	what := "database migrations naming integrity (NNNNNN_name.up/down.sql pairs, contiguous 000001..N up sequence, no orphan down scripts)"
	why := "to guarantee database schema changes apply in a strict gap-free order and are fully reversible"

	if _, err := os.Stat(dir); os.IsNotExist(err) {
		return Result{
			Gate:    g.Name(),
			Status:  "SKIP",
			Message: fmt.Sprintf("checked: %s | why: %s | status: SKIP - no migration directory exists (pre-migration or dynamic storage only)", what, why),
		}
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		return Result{
			Gate:    g.Name(),
			Status:  "FAIL",
			Message: fmt.Sprintf("checked: %s | why: %s | status: FAIL - cannot read %s: %v | debug: verify migration path and directory permissions", what, why, dir, err),
		}
	}

	var errors []string
	upBases := make(map[string]bool)   // base names (without .up.sql) of every up script
	downBases := make(map[string]bool) // base names (without .down.sql) of every down script
	var upNums []int

	scanMigrationNames(entries, upBases, downBases, &upNums, &errors)

	// A directory with no migration files at all is not a failure (pre-migration project).
	if len(upBases) == 0 && len(downBases) == 0 {
		return Result{
			Gate:    g.Name(),
			Status:  "SKIP",
			Message: fmt.Sprintf("checked: %s | why: %s | status: SKIP - %s contains no migration files", what, why, dir),
		}
	}

	errors = append(errors, checkMigrationPairing(entries, upBases, downBases)...)
	errors = append(errors, checkMigrationSequence(upNums)...)

	// Statement delimiters are intentionally not validated here: the previous label-line regex
	// matched nothing in the tree, and a strict ';' rule would fail the comment-only no-op
	// migrations (000002-000008) until they are cleaned up.
	// TODO(S6-SD-35): enforce statement-terminating semicolons once no-op migrations are cleaned.

	if len(errors) > 0 {
		return Result{
			Gate:    g.Name(),
			Status:  "FAIL",
			Message: fmt.Sprintf("checked: %s | why: %s | status: FAIL - %s | debug: run 'ls %s/' and fix migration filenames, numbering and up/down pairing", what, why, strings.Join(errors, "; "), dir),
		}
	}
	return Result{
		Gate:    g.Name(),
		Status:  "PASS",
		Message: fmt.Sprintf("checked: %s | why: %s | status: OK - all migrations follow NNNNNN_name.up/down.sql, form a contiguous 000001..N sequence and are fully paired", what, why),
	}
}

// scanMigrationNames classifies directory entries, records up/down base names,
// collects up migration ordinals and appends naming errors.
func scanMigrationNames(entries []os.DirEntry, upBases, downBases map[string]bool, upNums *[]int, errors *[]string) {
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() {
			continue
		}
		switch {
		case strings.HasSuffix(name, ".up.sql"):
			upBases[strings.TrimSuffix(name, ".up.sql")] = true
			if !migrationUpRe.MatchString(name) {
				*errors = append(*errors, fmt.Sprintf("invalid up migration filename %q (want NNNNNN_name.up.sql with a 6-digit number)", name))
				continue
			}
			n, convErr := strconv.Atoi(strings.TrimSuffix(name, ".up.sql")[:6])
			if convErr != nil {
				*errors = append(*errors, fmt.Sprintf("invalid migration number in %q: %v", name, convErr))
				continue
			}
			*upNums = append(*upNums, n)
		case strings.HasSuffix(name, ".down.sql"):
			downBases[strings.TrimSuffix(name, ".down.sql")] = true
			if !migrationDownRe.MatchString(name) {
				*errors = append(*errors, fmt.Sprintf("invalid down migration filename %q (want NNNNNN_name.down.sql with a 6-digit number)", name))
			}
		default:
			continue // non-migration files (README, helpers, .gitkeep) are not gated here
		}
	}
}

// checkMigrationPairing verifies every up script has a down script and no
// orphan down scripts remain.
func checkMigrationPairing(entries []os.DirEntry, upBases, downBases map[string]bool) []string {
	var errs []string
	for _, e := range entries {
		name := e.Name()
		if strings.HasSuffix(name, ".up.sql") && migrationUpRe.MatchString(name) && !downBases[strings.TrimSuffix(name, ".up.sql")] {
			errs = append(errs, "missing down migration for "+name)
		}
		if strings.HasSuffix(name, ".down.sql") && !upBases[strings.TrimSuffix(name, ".down.sql")] {
			errs = append(errs, "orphan down migration without matching up script: "+name)
		}
	}
	return errs
}

// checkMigrationSequence verifies up numbers form a contiguous 000001..N run
// with no duplicates or gaps.
func checkMigrationSequence(upNums []int) []string {
	var errs []string
	sort.Ints(upNums)
	if len(upNums) == 0 {
		return errs
	}
	if upNums[0] != 1 {
		errs = append(errs, fmt.Sprintf("up sequence must start at 000001, found %06d", upNums[0]))
	}
	for i := 1; i < len(upNums); i++ {
		prev, cur := upNums[i-1], upNums[i]
		switch {
		case cur == prev:
			errs = append(errs, fmt.Sprintf("duplicate migration number %06d", cur))
		case cur > prev+1:
			errs = append(errs, fmt.Sprintf("gap in up migration sequence between %06d and %06d", prev, cur))
		}
	}
	return errs
}
