// Package cyclecover owns the rule that takes a session out of the monthly
// close: a session is covered when a live class cycle of its class has
// anchor_start on or before the session date and either no coverage_until or
// a coverage_until on or after it. Covered sessions are billed by their
// class's cycles, so the monthly tally, the close gate and attendance
// reconciliation all skip them; uncovered sessions stay monthly.
//
// Every caller filters inside SQL, so the package renders the rule as one SQL
// fragment rather than a Go copy that production code would never run. It
// imports no feature package, so attendance, sessions and billing can share
// it without pulling each other into their import graphs.
package cyclecover

import (
	"fmt"
	"regexp"
)

// Billing period kinds — mirrors the billing_periods.kind CHECK.
const (
	KindTeacherMonth = "teacher_month"
	KindClassCycle   = "class_cycle"
)

// column is the whole grammar a caller's argument may use: a bare or
// table-qualified column reference. Nothing else can reach the fragment.
var column = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*(?:\.[A-Za-z_][A-Za-z0-9_]*)?$`)

// Covered renders the condition that the session identified by classIDCol
// and sessionDateCol is covered by a cycle chain of its class. Both
// arguments are column references written in code, never request input; a
// malformed one panics, so callers that render into package-level variables
// fail at process start or in a test run, never in a request. Negate it with
// a leading NOT to keep only the sessions the monthly close bills.
func Covered(classIDCol, sessionDateCol string) string {
	for _, c := range []string{classIDCol, sessionDateCol} {
		if !column.MatchString(c) {
			panic(fmt.Sprintf("cyclecover: %q is not a column reference", c))
		}
	}
	return fmt.Sprintf(`EXISTS (
		SELECT 1 FROM billing_periods cyclecover_bp
		WHERE cyclecover_bp.kind = '%s'
		  AND cyclecover_bp.deleted_at IS NULL
		  AND cyclecover_bp.class_id = %s
		  AND cyclecover_bp.anchor_start <= %s
		  AND (cyclecover_bp.coverage_until IS NULL OR %s <= cyclecover_bp.coverage_until))`,
		KindClassCycle, classIDCol, sessionDateCol, sessionDateCol)
}
