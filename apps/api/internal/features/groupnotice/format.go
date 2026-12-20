package groupnotice

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
)

// maxCycleMonths bounds the month list of one cycle; a real cycle spans a
// few months, and a corrupt span must not print a wall of numbers.
const maxCycleMonths = 24

// FormatDate writes a calendar date with its weekday, "Thứ 5 (09/07/2026)",
// or "Chủ nhật (12/07/2026)". t is a business date (its Y-M-D in its own
// location), as the billing tables store it.
func FormatDate(t time.Time) string {
	return fmt.Sprintf("%s (%02d/%02d/%d)", weekdayLong(t.Weekday()), t.Day(), int(t.Month()), t.Year())
}

func weekdayLong(d time.Weekday) string {
	if d == time.Sunday {
		return "Chủ nhật"
	}
	return "Thứ " + strconv.Itoa(int(d)+1)
}

// FormatWeekdays writes the weekdays of a schedule, Monday first and Sunday
// last: "Thứ 4 và Thứ 6", "Thứ 2, Thứ 4 và Thứ 6". Duplicates collapse.
func FormatWeekdays(days []time.Weekday) string {
	sorted := slices.Clone(days)
	// Sunday is 0 in time.Weekday; ranking it 7 puts it last.
	rank := func(d time.Weekday) int {
		if d == time.Sunday {
			return 7
		}
		return int(d)
	}
	slices.SortFunc(sorted, func(a, b time.Weekday) int { return rank(a) - rank(b) })
	sorted = slices.Compact(sorted)
	names := make([]string, 0, len(sorted))
	for _, d := range sorted {
		names = append(names, weekdayLong(d))
	}
	switch len(names) {
	case 0:
		return ""
	case 1:
		return names[0]
	}
	return strings.Join(names[:len(names)-1], ", ") + " và " + names[len(names)-1]
}

// FormatCycleMonths lists the months from start's month to end's month:
// "9,10,11"; across a year "12,1"; within one month "9". An end before the
// start gives the start month alone.
func FormatCycleMonths(start, end time.Time) string {
	y, m := start.Year(), start.Month()
	endKey := end.Year()*12 + int(end.Month())
	parts := []string{strconv.Itoa(int(m))}
	for len(parts) < maxCycleMonths {
		m++
		if m > time.December {
			m, y = time.January, y+1
		}
		if y*12+int(m) > endKey {
			break
		}
		parts = append(parts, strconv.Itoa(int(m)))
	}
	return strings.Join(parts, ",")
}

// FormatMonth writes a billing month, "12/2026".
func FormatMonth(year, month int) string {
	return fmt.Sprintf("%d/%d", month, year)
}

// MonthlyDueDate is the due date of month (year, month)'s tuition: day of
// the following month. day is 1..28, so it exists in every month.
func MonthlyDueDate(year, month, day int) time.Time {
	return time.Date(year, time.Month(month)+1, day, 0, 0, 0, 0, time.UTC)
}
