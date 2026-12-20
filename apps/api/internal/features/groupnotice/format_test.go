package groupnotice

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func day(s string) time.Time {
	t, err := time.Parse("2006-01-02", s)
	if err != nil {
		panic(err)
	}
	return t
}

func TestFormatDateWritesTheWeekdayFirst(t *testing.T) {
	require.Equal(t, "Thứ 5 (09/07/2026)", FormatDate(day("2026-07-09")))
	require.Equal(t, "Chủ nhật (12/07/2026)", FormatDate(day("2026-07-12")))
	require.Equal(t, "Thứ 2 (13/07/2026)", FormatDate(day("2026-07-13")))
	require.Equal(t, "Thứ 7 (11/07/2026)", FormatDate(day("2026-07-11")))
}

func TestFormatWeekdaysPutsSundayLast(t *testing.T) {
	require.Equal(t, "", FormatWeekdays(nil))
	require.Equal(t, "Thứ 4", FormatWeekdays([]time.Weekday{time.Wednesday}))
	require.Equal(t, "Thứ 4 và Thứ 6", FormatWeekdays([]time.Weekday{time.Friday, time.Wednesday}))
	require.Equal(t, "Thứ 2, Thứ 4 và Thứ 6",
		FormatWeekdays([]time.Weekday{time.Wednesday, time.Monday, time.Friday, time.Monday}))
	require.Equal(t, "Thứ 7 và Chủ nhật", FormatWeekdays([]time.Weekday{time.Sunday, time.Saturday}))
}

func TestFormatCycleMonthsSpansStartToEnd(t *testing.T) {
	require.Equal(t, "9,10,11", FormatCycleMonths(day("2026-09-23"), day("2026-11-27")))
	require.Equal(t, "12,1", FormatCycleMonths(day("2026-12-07"), day("2027-01-20")))
	require.Equal(t, "9", FormatCycleMonths(day("2026-09-02"), day("2026-09-30")))
	require.Equal(t, "9", FormatCycleMonths(day("2026-09-02"), day("2026-08-30")), "an end before the start")
	long := FormatCycleMonths(day("2020-01-01"), day("2030-01-01"))
	require.Len(t, strings.Split(long, ","), maxCycleMonths, "a corrupt span is capped")
}

func TestFormatMonthAndMonthlyDueDate(t *testing.T) {
	require.Equal(t, "12/2026", FormatMonth(2026, 12))
	require.Equal(t, "3/2027", FormatMonth(2027, 3))
	require.Equal(t, "Thứ 3 (05/01/2027)", FormatDate(MonthlyDueDate(2026, 12, 5)))
	require.Equal(t, day("2027-03-28"), MonthlyDueDate(2027, 2, 28))
}
