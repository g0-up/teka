package cyclecover

import (
	"strings"
	"testing"
)

func TestCoveredRendersTheCoverageRule(t *testing.T) {
	got := strings.Join(strings.Fields(Covered("cs.class_id", "cs.session_date")), " ")
	want := "EXISTS ( SELECT 1 FROM billing_periods cyclecover_bp" +
		" WHERE cyclecover_bp.kind = 'class_cycle'" +
		" AND cyclecover_bp.deleted_at IS NULL" +
		" AND cyclecover_bp.class_id = cs.class_id" +
		" AND cyclecover_bp.anchor_start <= cs.session_date" +
		" AND (cyclecover_bp.coverage_until IS NULL OR cs.session_date <= cyclecover_bp.coverage_until))"
	if got != want {
		t.Fatalf("Covered rendered\n%s\nwant\n%s", got, want)
	}
}

func TestCoveredAcceptsBareColumns(t *testing.T) {
	got := Covered("class_id", "session_date")
	if !strings.Contains(got, "cyclecover_bp.class_id = class_id") ||
		!strings.Contains(got, "cyclecover_bp.anchor_start <= session_date") {
		t.Fatalf("bare columns not rendered verbatim:\n%s", got)
	}
}

func TestCoveredRejectsAnythingButAColumn(t *testing.T) {
	for _, bad := range []string{
		"",
		"x; DROP TABLE billing_periods",
		"a'b",
		"cs.class_id -- comment",
		"cs.class_id OR true",
		"(SELECT id FROM classes LIMIT 1)",
		"a.b.c",
		"1cs.class_id",
		"$1",
	} {
		t.Run(bad, func(t *testing.T) {
			for name, build := range map[string]func(){
				"class":   func() { Covered(bad, "cs.session_date") },
				"session": func() { Covered("cs.class_id", bad) },
			} {
				if !panics(build) {
					t.Errorf("%s argument accepted %q", name, bad)
				}
			}
		})
	}
}

func panics(f func()) (didPanic bool) {
	defer func() { didPanic = recover() != nil }()
	f()
	return false
}
