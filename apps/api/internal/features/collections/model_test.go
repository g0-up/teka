package collections

import "testing"

func TestDerivePaymentStatus(t *testing.T) {
	cases := []struct {
		name      string
		due, paid int64
		want      string
	}{
		{"nothing due and nothing paid is not paid", 0, 0, StatusUnpaid},
		{"nothing due but money received is partial, not paid", 0, 50_000, StatusPartial},
		{"due and unpaid", 400_000, 0, StatusUnpaid},
		{"due and partly paid", 400_000, 150_000, StatusPartial},
		{"due and fully paid", 400_000, 400_000, StatusPaid},
		{"due and overpaid", 400_000, 500_000, StatusPaid},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := derivePaymentStatus(tc.due, tc.paid); got != tc.want {
				t.Fatalf("derivePaymentStatus(%d, %d) = %q, want %q", tc.due, tc.paid, got, tc.want)
			}
		})
	}
}

// TestPaymentStatusExprMatchesDerivePaymentStatus pins the SQL filter to the
// Go rule so a list filtered by status never disagrees with the status shown
// on its rows.
func TestPaymentStatusExprMatchesDerivePaymentStatus(t *testing.T) {
	want := "CASE WHEN i.total_due > 0 AND i.paid_amount >= i.total_due THEN 'paid' " +
		"WHEN i.paid_amount > 0 THEN 'partial' ELSE 'unpaid' END"
	if got := paymentStatusExpr("i.total_due", "i.paid_amount"); got != want {
		t.Fatalf("paymentStatusExpr =\n%s\nwant\n%s", got, want)
	}
}
