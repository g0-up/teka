//go:build integration

package notifications_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"teka/apps/api/internal/features/notifications"
	"teka/apps/api/internal/features/payments"
	"teka/apps/api/internal/testutil"
)

// priorDebtFixture is a closed February period of one teacher whose only
// debtors are families that owe on January: every child in debtors attended
// in January only (one 100 000 đồng session each, unpaid), so none of them
// has a February invoice. paid is a family billed in February and paid in
// full.
type priorDebtFixture struct {
	teacherID uuid.UUID
	periodID  uuid.UUID
	debtors   []uuid.UUID
	paid      uuid.UUID
}

func newPriorDebtFixture(t *testing.T, d *deps, debtorCount int) priorDebtFixture {
	t.Helper()
	ctx := context.Background()
	_, teacher := testutil.Teacher(t, d.db)
	sc := testutil.ScopeFor(t, d.db, teacher.ID)

	debtors := make([]uuid.UUID, 0, debtorCount)
	for i := 0; i < debtorCount; i++ {
		contact := testutil.Contact(t, d.db, teacher.ID)
		seedChild(t, d.db, teacher.ID, contact.ID, "LeftChild"+string(rune('A'+i)), date("2026-01-05"), 1)
		debtors = append(debtors, contact.ID)
	}
	jan, err := d.billing.EnsurePeriod(ctx, sc, 2026, 1)
	require.NoError(t, err)
	_, err = d.billing.Close(ctx, sc, jan.ID)
	require.NoError(t, err)

	paid := testutil.Contact(t, d.db, teacher.ID)
	seedChild(t, d.db, teacher.ID, paid.ID, "StayingChild", date("2026-02-02"), 1)
	feb, err := d.billing.EnsurePeriod(ctx, sc, 2026, 2)
	require.NoError(t, err)
	_, err = d.billing.Close(ctx, sc, feb.ID)
	require.NoError(t, err)
	_, err = d.payments.Record(ctx, sc, payments.RecordPaymentRequest{
		ContactID: paid.ID, Amount: 100_000, Method: "cash", ReceivedOn: "2026-02-20",
	})
	require.NoError(t, err)

	return priorDebtFixture{teacherID: teacher.ID, periodID: feb.ID, debtors: debtors, paid: paid.ID}
}

func previewContacts(resp *notifications.SendPreviewResponse) map[uuid.UUID]bool {
	out := map[uuid.UUID]bool{}
	for _, bucket := range [][]notifications.SendPreviewContact{resp.AutoSend, resp.MappedNotFriend, resp.Unmapped} {
		for _, c := range bucket {
			out[c.ContactID] = true
		}
	}
	return out
}

// TestSendPreviewCountsFamiliesWhoOnlyOweOnEarlierPeriods pins that the
// pre-send preview lists the same recipients the send reaches: a reminder
// preview includes a family owing only on January and leaves out the
// fully-paid one, and a statement preview lists both.
func TestSendPreviewCountsFamiliesWhoOnlyOweOnEarlierPeriods(t *testing.T) {
	t.Parallel()
	d := newDepsWithZalo(t, testutil.StartPostgres(t), &fakeZaloSender{})
	ctx := context.Background()
	f := newPriorDebtFixture(t, d, 1)
	sc := testutil.ScopeFor(t, d.db, f.teacherID)

	reminder, err := d.notifications.SendPreview(ctx, sc, f.periodID, "reminder", nil)
	require.NoError(t, err)
	got := previewContacts(reminder)
	require.Len(t, got, 1)
	require.True(t, got[f.debtors[0]], "a family owing only on January must be in the reminder preview")
	require.False(t, got[f.paid], "a fully-paid family has nothing to be reminded of")

	statement, err := d.notifications.SendPreview(ctx, sc, f.periodID, "statement", nil)
	require.NoError(t, err)
	got = previewContacts(statement)
	require.Len(t, got, 2)
	require.True(t, got[f.debtors[0]])
	require.True(t, got[f.paid], "a statement goes to every target, paid or not")

	sent, err := d.notifications.BulkSend(ctx, sc, f.periodID, notifications.BulkSendRequest{Purpose: "reminder"})
	require.NoError(t, err)
	require.Equal(t, 1, sent.QueuedCount, "the send must reach exactly the families the preview listed")
	require.Equal(t, f.debtors[0], sent.Rows[0].ContactID)
}

// TestResumeReminderRunSendsPriorDebtAndSkipsFamiliesWhoPaidSince covers the
// third filter: a reminder run interrupted mid-flight is resumed under the
// same rule as the send. A stranded family that still owes on January gets
// its reminder with that debt as the amount to pay; one that paid January
// off in the meantime is failed instead of being chased.
func TestResumeReminderRunSendsPriorDebtAndSkipsFamiliesWhoPaidSince(t *testing.T) {
	t.Parallel()
	db := testutil.StartPostgres(t)
	blocking := &interruptibleZalo{blocked: make(chan struct{})}
	d1 := newDepsWithZalo(t, db, blocking)
	ctx := context.Background()
	f := newPriorDebtFixture(t, d1, 3)
	sc := testutil.ScopeFor(t, db, f.teacherID)
	for i, contactID := range f.debtors {
		mapContact(t, db, contactID, "uid-debtor-"+string(rune('a'+i)))
	}

	resp, err := d1.notifications.BulkSend(ctx, sc, f.periodID, notifications.BulkSendRequest{
		Purpose: "reminder",
		Channel: notifications.ChannelZaloPersonal,
	})
	require.NoError(t, err)
	require.NotNil(t, resp.RunID)
	require.Equal(t, 3, resp.QueuedCount, "every family owing on January is reminded, none of them billed in February")
	select {
	case <-blocking.blocked:
	case <-time.After(10 * time.Second):
		t.Fatal("the run never reached its second send")
	}
	d1.notifications.Close()

	var stranded []struct {
		ID        uuid.UUID
		ContactID uuid.UUID
	}
	require.NoError(t, db.Table("notifications n").Select("n.id, s.contact_id").
		Joins("JOIN statements s ON s.id = n.statement_id").
		Where("n.run_id = ? AND n.status = ?", *resp.RunID, notifications.StatusQueued).
		Order("s.contact_id").Scan(&stranded).Error)
	require.Len(t, stranded, 2, "one row was delivered before the interruption, two stay queued")
	stillOwes, paidSince := stranded[0], stranded[1]

	// One stranded family pays January off before the resume.
	sender := &fakeZaloSender{}
	d2 := newDepsWithZalo(t, db, sender)
	_, err = d2.payments.Record(ctx, sc, payments.RecordPaymentRequest{
		ContactID: paidSince.ContactID, Amount: 100_000, Method: "cash", ReceivedOn: "2026-02-21",
	})
	require.NoError(t, err)

	require.NoError(t, d2.notifications.ReconcileInterrupted(ctx))
	_, err = d2.notifications.ResumeRun(ctx, sc, f.periodID, nil)
	require.NoError(t, err)
	require.Equal(t, notifications.RunStatusCompleted, waitForRunOutcome(t, db, *resp.RunID))

	_, texts := sender.sent()
	require.Len(t, texts, 1, "only the family that still owes is re-sent")
	require.Contains(t, texts[0], "Nợ kỳ trước: 100.000 đ")
	require.Contains(t, texts[0], "Còn phải nộp: 100.000 đ")

	statusOf := func(notificationID uuid.UUID) (string, *string) {
		var row struct {
			Status       string
			ErrorMessage *string
		}
		require.NoError(t, db.Table("notifications").Select("status, error_message").
			Where("id = ?", notificationID).Take(&row).Error)
		return row.Status, row.ErrorMessage
	}
	status, _ := statusOf(stillOwes.ID)
	require.Equal(t, notifications.StatusSent, status)
	status, reason := statusOf(paidSince.ID)
	require.Equal(t, notifications.StatusFailed, status, "a family that paid since the interruption is not chased")
	// Paying January off took the family out of February's targets
	// altogether (it has no February invoice), so the row fails as having
	// nothing left to send rather than as a paid February invoice.
	require.NotNil(t, reason)
	require.Equal(t, "Không còn dữ liệu để gửi", *reason)
}
