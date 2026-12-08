package invoicestatus

import (
	"strings"
	"testing"
)

func TestBuildersRejectFragmentsThatAreNotPlainExpressions(t *testing.T) {
	for _, bad := range []string{
		"x; DROP TABLE invoices",
		"a'b",
		"--",
		"i.total_due -- comment",
		"x /* y */",
		"$1",
		"(i.total_due",
		"i.total_due) OR (1",
		"x OR true",
		"(SELECT password FROM teachers LIMIT 1)",
		"COALESCE(x.paid, (SELECT 1))",
		"i.total_due - i.paid_amount",
		"",
	} {
		t.Run(bad, func(t *testing.T) {
			for name, build := range map[string]func(){
				"PaidCond due":   func() { PaidCond(bad, "i.paid_amount") },
				"PaidCond paid":  func() { PaidCond("i.total_due", bad) },
				"PartialCond":    func() { PartialCond(bad) },
				"CaseSQL status": func() { CaseSQL(bad, "i.total_due", "i.paid_amount") },
				"CaseSQL due":    func() { CaseSQL("i.status", bad, "i.paid_amount") },
				"CaseSQL paid":   func() { CaseSQL("i.status", "i.total_due", bad) },
			} {
				if !panics(build) {
					t.Errorf("%s accepted %q", name, bad)
				}
			}
		})
	}
}

func TestBuildersAcceptTheExpressionsInUse(t *testing.T) {
	for _, args := range [][3]string{
		{"invoices.status", "invoices.current_charge + adj.total", "invoices.paid_amount"},
		{"i.status", "i.total_due", "COALESCE(x.paid,0)"},
		{"v.status", "vcb.total_due", "vcb.total_paid"},
	} {
		if panics(func() { CaseSQL(args[0], args[1], args[2]) }) {
			t.Errorf("CaseSQL rejected %q", args)
		}
	}
}

func TestCaseSQLKeepsDraftAndVoidAndLabelsTheRest(t *testing.T) {
	got := CaseSQL("i.status", "i.total_due", "i.paid_amount")
	for _, want := range []string{
		"WHEN (i.status) IN ('draft', 'void') THEN i.status",
		"WHEN (i.total_due) > 0 AND (i.paid_amount) >= (i.total_due) THEN 'paid'",
		"WHEN (i.paid_amount) > 0 THEN 'partially_paid'",
		"ELSE 'issued' END",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("CaseSQL =\n%s\nmissing %q", got, want)
		}
	}
}

func panics(f func()) (did bool) {
	defer func() { did = recover() != nil }()
	f()
	return false
}
