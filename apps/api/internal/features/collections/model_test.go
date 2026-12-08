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
