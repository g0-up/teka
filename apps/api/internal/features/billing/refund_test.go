package billing

import (
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"teka/apps/api/internal/shared/apperror"
	"teka/apps/api/internal/shared/id"
)

func day(s string) time.Time {
	d, err := time.Parse(dateLayout, s)
	if err != nil {
		panic(err)
	}
	return d
}

func days(ss ...string) []time.Time {
	out := make([]time.Time, len(ss))
	for i, s := range ss {
		out[i] = day(s)
	}
	return out
}

func TestRemainingSessionsCountsWhatFollowsTheWithdrawal(t *testing.T) {
	counted := days("2026-12-01", "2026-12-03", "2026-12-08", "2026-12-10")
	cases := []struct {
		name     string
		count    int
		billable int
		counted  []time.Time
		endedOn  time.Time
		want     int
	}{
		{"before the first session", 4, 4, counted, day("2026-11-30"), 4},
		{"a session on the end date is taught", 4, 4, counted, day("2026-12-03"), 2},
		{"between sessions", 4, 4, counted, day("2026-12-05"), 2},
		{"after the last session", 4, 4, counted, day("2026-12-31"), 0},
		{"unplaced sessions still remain", 8, 8, counted, day("2026-12-31"), 4},
		{"never more than the line billed", 4, 3, counted, day("2026-11-30"), 3},
		{"a prorated line caps it", 4, 1, counted, day("2026-12-05"), 1},
		{"a non-positive billable count refunds nothing", 4, 0, counted, day("2026-11-30"), 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			require.Equal(t, c.want, remainingSessions(c.count, c.billable, c.counted, c.endedOn))
		})
	}
}

func TestRefundPayoutNeverExceedsTheRefundOrTheExcess(t *testing.T) {
	cases := []struct {
		name                   string
		amount, paid, newTotal int64
		want                   int64
	}{
		{"paid in full hands the whole refund back", 100_000, 400_000, 300_000, 100_000},
		{"part paid hands back only the excess", 100_000, 350_000, 300_000, 50_000},
		{"part paid below the new total hands nothing back", 100_000, 200_000, 300_000, 0},
		{"unpaid hands nothing back", 100_000, 0, 300_000, 0},
		{"an overpaid invoice still caps at the refund", 100_000, 500_000, 300_000, 100_000},
		{"a zero refund hands nothing back", 0, 400_000, 400_000, 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			require.Equal(t, c.want, refundPayout(c.amount, c.paid, c.newTotal))
		})
	}
}

func TestRefundNeedsNoteForAnEditOrABackdate(t *testing.T) {
	today := day("2026-12-17")
	require.False(t, refundNeedsNote(100, 100, today, today), "the suggestion on today needs no note")
	require.False(t, refundNeedsNote(100, 100, day("2026-12-20"), today), "a future end date is not a backdate")
	require.True(t, refundNeedsNote(90, 100, today, today), "an edited amount needs a note")
	require.True(t, refundNeedsNote(100, 100, day("2026-12-16"), today), "a backdated end needs a note")
}

func TestRefundEndDate(t *testing.T) {
	today := day("2026-12-17")
	open := &refundEnrollment{StartedOn: day("2026-09-01")}
	ended := day("2026-12-10")
	closed := &refundEnrollment{StartedOn: day("2026-09-01"), EndedOn: &ended}

	got, err := refundEndDate(open, "", today)
	require.NoError(t, err)
	require.True(t, got.Equal(today), "an open enrollment defaults to today")

	got, err = refundEndDate(open, "2026-12-05", today)
	require.NoError(t, err)
	require.True(t, got.Equal(day("2026-12-05")))

	got, err = refundEndDate(closed, "", today)
	require.NoError(t, err)
	require.True(t, got.Equal(ended), "an ended enrollment defaults to its end date")

	got, err = refundEndDate(closed, "2026-12-10", today)
	require.NoError(t, err)
	require.True(t, got.Equal(ended))

	for name, c := range map[string]struct {
		e   *refundEnrollment
		raw string
	}{
		"another date than the stored end": {closed, "2026-12-11"},
		"before the start":                 {open, "2026-08-31"},
		"malformed":                        {open, "17/12/2026"},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := refundEndDate(c.e, c.raw, today)
			appErr := apperror.From(err)
			require.Equal(t, http.StatusUnprocessableEntity, appErr.Status)
			require.NotEmpty(t, appErr.Fields["ended_on"])
		})
	}
}

// settledCycle is a cycle whose dates are settled, so pickRefundInvoice reads
// its last session without projecting the class's calendar.
func settledCycle(no int, start, end string) Cycle {
	until := day(end)
	return Cycle{ID: id.New(), CycleNo: no, SessionCount: 4, PeriodStart: day(start), PeriodEnd: day(end), CoverageUntil: &until}
}

func invoiceRow(c Cycle, refunded bool) refundInvoiceRow {
	return refundInvoiceRow{Invoice: Invoice{ID: id.New(), PeriodID: c.ID, Status: "issued"}, Refunded: refunded}
}

func requireCode(t *testing.T, err error, code string) {
	t.Helper()
	appErr := apperror.From(err)
	require.Equal(t, code, appErr.Code, "got %v", err)
	require.Equal(t, http.StatusConflict, appErr.Status)
}

func TestPickRefundInvoice(t *testing.T) {
	c1 := settledCycle(1, "2026-11-01", "2026-11-28")
	c2 := settledCycle(2, "2026-12-01", "2026-12-26")
	cycles := map[uuid.UUID]Cycle{c1.ID: c1, c2.ID: c2}
	view := &chainView{}

	t.Run("the cycle the withdrawal falls in", func(t *testing.T) {
		r1, r2 := invoiceRow(c1, false), invoiceRow(c2, false)
		got, c, err := pickRefundInvoice([]refundInvoiceRow{r1, r2}, cycles, view, day("2026-12-10"))
		require.NoError(t, err)
		require.Equal(t, r2.ID, got.ID)
		require.Equal(t, c2.ID, c.ID)
	})
	t.Run("an earlier cycle still running wins", func(t *testing.T) {
		r1, r2 := invoiceRow(c1, false), invoiceRow(c2, false)
		got, _, err := pickRefundInvoice([]refundInvoiceRow{r1, r2}, cycles, view, day("2026-11-15"))
		require.NoError(t, err)
		require.Equal(t, r1.ID, got.ID)
	})
	t.Run("a withdrawal on the last session day moves on", func(t *testing.T) {
		r1, r2 := invoiceRow(c1, false), invoiceRow(c2, false)
		got, _, err := pickRefundInvoice([]refundInvoiceRow{r1, r2}, cycles, view, day("2026-11-28"))
		require.NoError(t, err)
		require.Equal(t, r2.ID, got.ID)
	})
	t.Run("an already refunded cycle is skipped for the next", func(t *testing.T) {
		r1, r2 := invoiceRow(c1, true), invoiceRow(c2, false)
		got, _, err := pickRefundInvoice([]refundInvoiceRow{r1, r2}, cycles, view, day("2026-11-15"))
		require.NoError(t, err)
		require.Equal(t, r2.ID, got.ID)
	})
	t.Run("every open cycle refunded is a repeat", func(t *testing.T) {
		r2 := invoiceRow(c2, true)
		_, _, err := pickRefundInvoice([]refundInvoiceRow{invoiceRow(c1, false), r2}, cycles, view, day("2026-12-10"))
		requireCode(t, err, CodeRefundExists)
		var detailed *DetailedError
		require.True(t, errors.As(err, &detailed))
		require.Equal(t, RefundExistsDetails{InvoiceID: r2.ID}, detailed.Details)
	})
	t.Run("after every cycle the latest invoice is reduced", func(t *testing.T) {
		r1, r2 := invoiceRow(c1, false), invoiceRow(c2, false)
		got, _, err := pickRefundInvoice([]refundInvoiceRow{r1, r2}, cycles, view, day("2027-01-15"))
		require.NoError(t, err)
		require.Equal(t, r2.ID, got.ID)
	})
	t.Run("after every cycle a refunded latest invoice is a repeat", func(t *testing.T) {
		_, _, err := pickRefundInvoice([]refundInvoiceRow{invoiceRow(c1, false), invoiceRow(c2, true)}, cycles, view, day("2027-01-15"))
		requireCode(t, err, CodeRefundExists)
	})
	t.Run("no invoice", func(t *testing.T) {
		_, _, err := pickRefundInvoice(nil, cycles, view, day("2026-12-10"))
		requireCode(t, err, CodeRefundNoInvoice)
	})
	t.Run("two invoices in one cycle", func(t *testing.T) {
		_, _, err := pickRefundInvoice([]refundInvoiceRow{invoiceRow(c2, false), invoiceRow(c2, false)}, cycles, view, day("2026-12-10"))
		requireCode(t, err, CodeRefundInvoiceAmbiguous)
	})
}

func TestParseRefundRequest(t *testing.T) {
	reason := id.New().String()
	amount := int64(120_000)
	blank := "   "
	note := "  moved away  "

	in, err := parseRefundRequest(CreateRefundRequest{EndedOn: "2026-12-17", ReasonItemID: reason, Amount: &amount, Note: &note})
	require.NoError(t, err)
	require.Equal(t, amount, in.amount)
	require.Equal(t, reason, in.reasonID.String())
	require.NotNil(t, in.note)
	require.Equal(t, "moved away", *in.note)

	in, err = parseRefundRequest(CreateRefundRequest{EndedOn: "2026-12-17", ReasonItemID: reason, Amount: &amount, Note: &blank})
	require.NoError(t, err)
	require.Nil(t, in.note, "a blank note is no note")

	zero := int64(0)
	in, err = parseRefundRequest(CreateRefundRequest{EndedOn: "2026-12-17", ReasonItemID: reason, Amount: &zero})
	require.NoError(t, err)
	require.Zero(t, in.amount, "a zero refund ends the enrollment without money")

	negative := int64(-1)
	for field, req := range map[string]CreateRefundRequest{
		"ended_on":       {ReasonItemID: reason, Amount: &amount},
		"reason_item_id": {EndedOn: "2026-12-17", ReasonItemID: "nope", Amount: &amount},
		"amount":         {EndedOn: "2026-12-17", ReasonItemID: reason},
	} {
		_, err := parseRefundRequest(req)
		require.NotEmpty(t, apperror.From(err).Fields[field], field)
	}
	_, err = parseRefundRequest(CreateRefundRequest{EndedOn: "2026-12-17", ReasonItemID: reason, Amount: &negative})
	require.NotEmpty(t, apperror.From(err).Fields["amount"])
}

func TestRefundResponseActions(t *testing.T) {
	payout := id.New()
	reversedAt := time.Now()
	cancelledAt := time.Now()
	base := RefundRow{Refund: Refund{ID: id.New(), Amount: 100_000, EndedOn: day("2026-12-10")}}
	overCollected := &Invoice{Status: "paid", TotalDue: 300_000, PaidAmount: 400_000}
	settled := &Invoice{Status: "paid", TotalDue: 300_000, PaidAmount: 300_000}

	r := refundResponse(base, overCollected, true)
	require.Equal(t, PayoutNone, r.PayoutState)
	require.True(t, r.CanCancel)
	require.True(t, r.CanRecordPayout, "the invoice holds money beyond its new total")
	require.Equal(t, "2026-12-10", r.EndedOn)

	r = refundResponse(base, settled, true)
	require.True(t, r.CanCancel)
	require.False(t, r.CanRecordPayout, "nothing to pay back")

	live := base
	live.PayoutPaymentID = &payout
	r = refundResponse(live, settled, true)
	require.Equal(t, PayoutLive, r.PayoutState)
	require.False(t, r.CanCancel, "a standing payout must be reversed first")
	require.False(t, r.CanRecordPayout)

	reversed := live
	reversed.PayoutReversedAt = &reversedAt
	r = refundResponse(reversed, overCollected, true)
	require.Equal(t, PayoutReversed, r.PayoutState)
	require.True(t, r.CanCancel)
	require.True(t, r.CanRecordPayout, "a reversed payout can be recorded again")

	r = refundResponse(reversed, overCollected, false)
	require.False(t, r.CanCancel, "only the owner acts on a refund")
	require.False(t, r.CanRecordPayout)

	cancelled := base
	cancelled.CancelledAt = &cancelledAt
	r = refundResponse(cancelled, overCollected, true)
	require.False(t, r.CanCancel)
	require.False(t, r.CanRecordPayout)
}
