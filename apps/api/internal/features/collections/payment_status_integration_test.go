//go:build integration

package collections

import (
	"testing"

	"github.com/stretchr/testify/require"

	"teka/apps/api/internal/testutil"
)

// The status a row shows (derivePaymentStatus, in Go) and the status a list
// filters on (paymentStatusExpr, in Postgres) must agree on every due/paid
// pair, or a filtered list would hide rows whose label matches the filter.
func TestPaymentStatusFilterAgreesWithTheRowLabelInPostgres(t *testing.T) {
	t.Parallel()
	db := testutil.StartPostgres(t)

	expr := paymentStatusExpr("v.due", "v.paid")
	for _, tc := range []struct {
		name      string
		due, paid int64
	}{
		{"nothing due and nothing paid", 0, 0},
		{"nothing due with money received", 0, 50_000},
		{"a credit with nothing received", -20_000, 0},
		{"a credit with money received", -20_000, 50_000},
		{"due and unpaid", 400_000, 0},
		{"due and partly paid", 400_000, 150_000},
		{"due and paid exactly", 400_000, 400_000},
		{"due and overpaid", 400_000, 500_000},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var got string
			require.NoError(t, db.Raw(
				`SELECT `+expr+` FROM (VALUES (?::bigint, ?::bigint)) v(due, paid)`, tc.due, tc.paid,
			).Scan(&got).Error)
			require.Equal(t, derivePaymentStatus(tc.due, tc.paid), got)
		})
	}
}
