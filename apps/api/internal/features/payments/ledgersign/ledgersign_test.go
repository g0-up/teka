package ledgersign

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestSignedRendersKindAndReversalSigns(t *testing.T) {
	require.Equal(t,
		"((CASE WHEN p.kind = 'refund' THEN -1 ELSE 1 END) * CASE WHEN p.reverses_payment_id IS NULL THEN pa.amount ELSE -pa.amount END)",
		Signed("p", "pa.amount"))
	require.Equal(t,
		"((CASE WHEN payments.kind = 'refund' THEN -1 ELSE 1 END) * CASE WHEN payments.reverses_payment_id IS NULL THEN amount ELSE -amount END)",
		Signed("payments", "amount"))
}

func TestFragmentsOutsideTheGrammarPanic(t *testing.T) {
	for _, bad := range []func(){
		func() { KindSign("p; DROP TABLE payments") },
		func() { KindSign("p.kind") },
		func() { Signed("p", "pa.amount OR true") },
		func() { Signed("p", "(SELECT 1)") },
	} {
		require.Panics(t, bad)
	}
}
