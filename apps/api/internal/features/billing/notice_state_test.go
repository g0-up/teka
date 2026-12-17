package billing

import (
	"testing"
	"time"
)

func TestCycleNoticeFiguresState(t *testing.T) {
	due := time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC)
	sameDayOtherZone := time.Date(2026, 12, 20, 0, 0, 0, 0, time.FixedZone("ICT", 7*3600))
	later := due.AddDate(0, 0, 5)
	cases := []struct {
		name string
		in   CycleNoticeFigures
		want string
	}{
		{"never delivered", CycleNoticeFigures{CurrentTotalDue: 800000, CurrentDueOn: &due}, NoticeStateNotSent},
		{"figures unchanged", CycleNoticeFigures{Sent: true, RenderedTotalDue: 800000, RenderedDueOn: &due, CurrentTotalDue: 800000, CurrentDueOn: &sameDayOtherZone}, NoticeStateSent},
		{"total moved", CycleNoticeFigures{Sent: true, RenderedTotalDue: 800000, RenderedDueOn: &due, CurrentTotalDue: 750000, CurrentDueOn: &due}, NoticeStateChangedAfterSend},
		{"due date moved", CycleNoticeFigures{Sent: true, RenderedTotalDue: 800000, RenderedDueOn: &due, CurrentTotalDue: 800000, CurrentDueOn: &later}, NoticeStateChangedAfterSend},
		{"due date cleared", CycleNoticeFigures{Sent: true, RenderedTotalDue: 800000, RenderedDueOn: &due, CurrentTotalDue: 800000}, NoticeStateChangedAfterSend},
		{"neither has a due date", CycleNoticeFigures{Sent: true, RenderedTotalDue: 0, CurrentTotalDue: 0}, NoticeStateSent},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.in.State(); got != tc.want {
				t.Errorf("State() = %q, want %q", got, tc.want)
			}
		})
	}
}
