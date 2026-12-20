package groupnotice

import (
	"strconv"
	"time"

	"teka/apps/api/internal/features/classes"
	"teka/apps/api/internal/features/statements"
)

// Values holds one already-formatted string per catalog key. It is the only
// input a template can read: every field is about the class, its period or
// the center, never a family. An empty field drops the lines that use it.
type Values struct {
	TenLop           string
	MaLop            string
	LichHoc          string
	HanDong          string
	ChuyenKhoan      string
	LinkLichHoc      string
	DotSo            string
	DotSoBuoi        string
	DotBatDau        string
	DotDuKienKetThuc string
	ThangDot         string
	HocPhiDot        string
	DotTruocSoBuoi   string
	DotTruocBatDau   string
	DotTruocKetThuc  string
	Thang            string
}

// lookup returns the value of key; an unknown key reads as empty.
func (v Values) lookup(key string) string {
	switch key {
	case KeyTenLop:
		return v.TenLop
	case KeyMaLop:
		return v.MaLop
	case KeyLichHoc:
		return v.LichHoc
	case KeyHanDong:
		return v.HanDong
	case KeyChuyenKhoan:
		return v.ChuyenKhoan
	case KeyLinkLichHoc:
		return v.LinkLichHoc
	case KeyDotSo:
		return v.DotSo
	case KeyDotSoBuoi:
		return v.DotSoBuoi
	case KeyDotBatDau:
		return v.DotBatDau
	case KeyDotDuKienKetThuc:
		return v.DotDuKienKetThuc
	case KeyThangDot:
		return v.ThangDot
	case KeyHocPhiDot:
		return v.HocPhiDot
	case KeyDotTruocSoBuoi:
		return v.DotTruocSoBuoi
	case KeyDotTruocBatDau:
		return v.DotTruocBatDau
	case KeyDotTruocKetThuc:
		return v.DotTruocKetThuc
	case KeyThang:
		return v.Thang
	}
	return ""
}

// valueInput is everything the values are built from.
type valueInput struct {
	class *classes.Class
	// facts is the period the notice speaks about; nil when the class has
	// none yet, which leaves every period variable empty.
	facts *statements.GroupNoticeFacts
	// scheduleLink is the class's public schedule URL while the link is
	// active, else empty.
	scheduleLink  string
	monthlyDueDay *int
	today         time.Time
}

// buildValues formats the variables. A cycle fills the cycle keys, a month
// fills thang; han_dong is the cycle's due date or, for a month, the
// center's due day of the following month.
func buildValues(in valueInput) Values {
	v := Values{LinkLichHoc: in.scheduleLink}
	if in.class != nil {
		v.TenLop = in.class.Name
		v.MaLop = in.class.Code
		v.LichHoc = FormatWeekdays(weekdaysOn(in.class.Schedules, in.today))
	}
	f := in.facts
	if f == nil {
		return v
	}
	if len(f.Weekdays) > 0 {
		v.LichHoc = FormatWeekdays(f.Weekdays)
	}
	if v.MaLop == "" {
		v.MaLop = f.ClassCode
	}
	v.ChuyenKhoan = f.TransferText()
	if !f.IsCycle() {
		if f.Year > 0 && f.Month >= 1 && f.Month <= 12 {
			v.Thang = FormatMonth(f.Year, f.Month)
			if d := in.monthlyDueDay; d != nil && *d >= 1 && *d <= 28 {
				v.HanDong = FormatDate(MonthlyDueDate(f.Year, f.Month, *d))
			}
		}
		return v
	}
	if f.DueOn != nil {
		v.HanDong = FormatDate(*f.DueOn)
	}
	v.DotSo = positive(f.CycleNo)
	v.DotSoBuoi = positive(f.SessionCount)
	v.HocPhiDot = f.TuitionText()
	if !f.Start.IsZero() {
		v.DotBatDau = FormatDate(f.Start)
		v.ThangDot = FormatCycleMonths(f.Start, f.End)
	}
	if !f.End.IsZero() {
		v.DotDuKienKetThuc = FormatDate(f.End)
	}
	if p := f.Previous; p != nil {
		v.DotTruocSoBuoi = positive(p.SessionCount)
		v.DotTruocBatDau = FormatDate(p.First)
		v.DotTruocKetThuc = FormatDate(p.Last)
	}
	return v
}

// weekdaysOn lists the weekdays of the schedule rows in force on day.
func weekdaysOn(schedules []classes.Schedule, day time.Time) []time.Weekday {
	var out []time.Weekday
	for _, s := range schedules {
		if s.EffectiveFrom.After(day) || (s.EffectiveTo != nil && s.EffectiveTo.Before(day)) {
			continue
		}
		out = append(out, time.Weekday(s.Weekday))
	}
	return out
}

func positive(n int) string {
	if n <= 0 {
		return ""
	}
	return strconv.Itoa(n)
}
