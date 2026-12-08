//go:build integration

package invoicestatus_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"teka/apps/api/internal/features/billing/invoicestatus"
	"teka/apps/api/internal/testutil"
)

// The rule is only ever evaluated by Postgres, so it is checked there: each
// row runs through the exact CASE expression every recompute embeds.
func TestCaseSQLAppliesTheInvoiceStatusRuleInPostgres(t *testing.T) {
	t.Parallel()
	db := testutil.StartPostgres(t)

	cases := []struct {
		name      string
		status    string
		due, paid int64
		want      string
	}{
		{"draft stays draft even when fully paid", invoicestatus.Draft, 100_000, 100_000, invoicestatus.Draft},
		{"void stays void even when overpaid", invoicestatus.Void, 100_000, 500_000, invoicestatus.Void},
		{"nothing due and nothing paid is issued", invoicestatus.Paid, 0, 0, invoicestatus.Issued},
		{"a credit with money received is not paid", invoicestatus.Paid, -20_000, 100_000, invoicestatus.PartiallyPaid},
		{"a credit with nothing received is issued", invoicestatus.Issued, -20_000, 0, invoicestatus.Issued},
		{"nothing due with money received is not paid", invoicestatus.Paid, 0, 100_000, invoicestatus.PartiallyPaid},
		{"due and nothing paid is issued", invoicestatus.PartiallyPaid, 100_000, 0, invoicestatus.Issued},
		{"due and partly paid", invoicestatus.Issued, 100_000, 40_000, invoicestatus.PartiallyPaid},
		{"due and paid exactly", invoicestatus.PartiallyPaid, 100_000, 100_000, invoicestatus.Paid},
		{"due and overpaid", invoicestatus.Issued, 100_000, 120_000, invoicestatus.Paid},
	}
	expr := invoicestatus.CaseSQL("v.status", "v.due", "v.paid")
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var got string
			require.NoError(t, db.Raw(
				`SELECT `+expr+` FROM (VALUES (?::text, ?::bigint, ?::bigint)) v(status, due, paid)`,
				tc.status, tc.due, tc.paid,
			).Scan(&got).Error)
			require.Equal(t, tc.want, got)
		})
	}
}
