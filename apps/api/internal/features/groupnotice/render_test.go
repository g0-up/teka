package groupnotice

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"teka/apps/api/internal/features/classes"
	"teka/apps/api/internal/features/statements"
	"teka/apps/api/internal/features/zalo/protocol"
)

// sampleCycleTemplate is the owner's own notice, as given, written as a
// template; the "..." are part of the owner's text.
const sampleCycleTemplate = `[THÔNG BÁO HỌC PHÍ THÁNG {thang_dot}]

❣️Lời đầu tiên, trung tâm chân thành cảm ơn sự tin tưởng và đồng hành của ba mẹ cùng các bạn học sinh trong thời gian vừa qua.

✅ Từ {dot_truoc_bat_dau} đến {dot_truoc_ket_thuc}, các con hoàn thành {dot_truoc_so_buoi} buổi học của đợt hiện tại. Ba mẹ có thể vào app ... → Lịch học để xem lại nội dung từng buổi.

📌 Từ {dot_bat_dau}, học phí của các con được tính cho {dot_so_buoi} buổi tiếp theo, theo lịch học cố định vào {lich_hoc} hằng tuần. Nếu không có buổi nghỉ phát sinh, đợt học dự kiến kết thúc vào {dot_du_kien_ket_thuc}.

📌 Hóa đơn học phí đã được cập nhật trên app. Ba mẹ vui lòng hoàn thành học phí trước ngày {han_dong} để ...

Trung tâm cảm ơn @All ba mẹ và các bạn nhiều ạ!`

const sampleCycleText = `[THÔNG BÁO HỌC PHÍ THÁNG 9,10,11]

❣️Lời đầu tiên, trung tâm chân thành cảm ơn sự tin tưởng và đồng hành của ba mẹ cùng các bạn học sinh trong thời gian vừa qua.

✅ Từ Thứ 5 (09/07/2026) đến Thứ 6 (18/09/2026), các con hoàn thành 20 buổi học của đợt hiện tại. Ba mẹ có thể vào app ... → Lịch học để xem lại nội dung từng buổi.

📌 Từ Thứ 4 (23/09/2026), học phí của các con được tính cho 20 buổi tiếp theo, theo lịch học cố định vào Thứ 4 và Thứ 6 hằng tuần. Nếu không có buổi nghỉ phát sinh, đợt học dự kiến kết thúc vào Thứ 6 (27/11/2026).

📌 Hóa đơn học phí đã được cập nhật trên app. Ba mẹ vui lòng hoàn thành học phí trước ngày Thứ 4 (30/09/2026) để ...

Trung tâm cảm ơn @All ba mẹ và các bạn nhiều ạ!`

var transfer = &statements.TransferAccount{BankName: "VCB", AccountNumber: "0123456789", AccountHolder: "NGUYEN VAN A"}

const scheduleURL = "https://teka.example/s/abc"

// secondCycle is cycle 2 of a Wednesday and Friday class: 20 sessions from
// Wednesday 23/09/2026 to Friday 27/11/2026, after a first cycle of 20.
func secondCycle() *statements.GroupNoticeFacts {
	due := day("2026-09-30")
	return &statements.GroupNoticeFacts{
		Kind:         "class_cycle",
		ClassCode:    "TA2",
		CycleNo:      2,
		SessionCount: 20,
		Start:        day("2026-09-23"),
		End:          day("2026-11-27"),
		DueOn:        &due,
		UnitPrice:    250_000,
		Weekdays:     []time.Weekday{time.Wednesday, time.Friday},
		Previous:     &statements.PreviousCycle{CycleNo: 1, SessionCount: 20, First: day("2026-07-09"), Last: day("2026-09-18")},
		Transfer:     transfer,
		Issued:       true,
		Timezone:     "Asia/Ho_Chi_Minh",
	}
}

func december() *statements.GroupNoticeFacts {
	return &statements.GroupNoticeFacts{
		Kind: "teacher_month", ClassCode: "T6A", Start: day("2026-12-01"), End: day("2026-12-31"),
		Year: 2026, Month: 12, Transfer: transfer,
	}
}

func class(name string) *classes.Class {
	return &classes.Class{Name: name, Code: "T6A"}
}

func ptr[T any](v T) *T { return &v }

func render(t *testing.T, m Model, body string, in valueInput) Rendered {
	t.Helper()
	out, err := Render(m, body, buildValues(in))
	require.NoError(t, err)
	return out
}

// mentionAt is the @All mention at the n-th (0-based) "@All" of text.
func mentionAt(text string, n int) Mention {
	idx := -1
	for i := 0; i <= n; i++ {
		next := strings.Index(text[idx+1:], "@All")
		if next < 0 {
			panic("fewer @All than asked")
		}
		idx += next + 1
	}
	return Mention{Pos: protocol.UTF16Len(text[:idx]), Len: 4, UID: "-1"}
}

func TestTheOwnersSampleRendersWordForWord(t *testing.T) {
	out := render(t, ModelCycle, sampleCycleTemplate, valueInput{
		class: &classes.Class{Name: "Tiếng Anh 2", Code: "TA2"},
		facts: secondCycle(),
		today: day("2026-09-20"),
	})
	require.Equal(t, sampleCycleText, out.Text)
	require.Empty(t, out.Dropped)
	require.Equal(t, protocol.UTF16Len(sampleCycleText), out.Units)
	require.Equal(t, []Mention{mentionAt(out.Text, 0)}, out.Mentions)
}

func TestTheSystemCycleTemplateFillsEveryLine(t *testing.T) {
	out := render(t, ModelCycle, DefaultCycleTemplate, valueInput{
		class: class("Tiếng Anh 2"), facts: secondCycle(), scheduleLink: scheduleURL, today: day("2026-09-20"),
	})
	require.Empty(t, out.Dropped)
	require.Contains(t, out.Text, "[THÔNG BÁO HỌC PHÍ THÁNG 9,10,11]")
	require.Contains(t, out.Text, "💳 Chuyển khoản: VCB · STK 0123456789 · NGUYEN VAN A")
	require.Contains(t, out.Text, "tại: "+scheduleURL)
	require.Contains(t, out.Text, "trước ngày Thứ 4 (30/09/2026).")
}

func TestPerSessionDueDateIsTheDueDayOfTheNextMonth(t *testing.T) {
	out := render(t, ModelPerSession, DefaultPerSessionTemplate, valueInput{
		class: class("Toán 6A"), facts: december(), scheduleLink: scheduleURL, monthlyDueDay: ptr(5),
	})
	require.Equal(t, `[THÔNG BÁO HỌC PHÍ THÁNG 12/2026]

Lớp Toán 6A đã chốt học phí tháng 12/2026.
📌 Ba mẹ vui lòng hoàn thành học phí trước ngày Thứ 3 (05/01/2027).
💳 Chuyển khoản: VCB · STK 0123456789 · NGUYEN VAN A
Lịch học của lớp: https://teka.example/s/abc

Trung tâm cảm ơn @All ba mẹ và các bạn nhiều ạ!`, out.Text)
	require.Empty(t, out.Dropped)

	out = render(t, ModelPerSession, DefaultPerSessionTemplate, valueInput{
		class: class("Toán 6A"), facts: december(), scheduleLink: scheduleURL,
	})
	require.NotContains(t, out.Text, "trước ngày")
	require.Contains(t, out.Text, "Lớp Toán 6A đã chốt học phí tháng 12/2026.")
	require.Equal(t, []DroppedLine{{Line: 4, Variable: KeyHanDong}}, out.Dropped)
}

func TestLinesWithoutAValueLeaveTheNotice(t *testing.T) {
	first := secondCycle()
	first.CycleNo, first.Previous = 1, nil
	out := render(t, ModelCycle, sampleCycleTemplate, valueInput{class: class("Tiếng Anh 2"), facts: first})
	require.NotContains(t, out.Text, "✅")
	require.NotContains(t, out.Text, "\n\n\n", "blank lines left by a dropped line collapse")
	require.Equal(t, []DroppedLine{{Line: 5, Variable: KeyDotTruocBatDau}}, out.Dropped)

	noTransfer := secondCycle()
	noTransfer.Transfer = nil
	out = render(t, ModelCycle, DefaultCycleTemplate, valueInput{
		class: class("Tiếng Anh 2"), facts: noTransfer, scheduleLink: scheduleURL,
	})
	require.NotContains(t, out.Text, "Chuyển khoản")
	require.Contains(t, out.Text, scheduleURL)

	out = render(t, ModelCycle, DefaultCycleTemplate, valueInput{class: class("Tiếng Anh 2"), facts: secondCycle()})
	require.NotContains(t, out.Text, "lịch học của lớp tại")
	require.Contains(t, out.Text, "Chuyển khoản")
}

func TestWithoutAPeriodOnlyClassLinesRemain(t *testing.T) {
	out := render(t, ModelPerSession, DefaultPerSessionTemplate, valueInput{
		class: class("Toán 6A"), scheduleLink: scheduleURL,
	})
	require.Equal(t, "Lịch học của lớp: "+scheduleURL+"\n\nTrung tâm cảm ơn @All ba mẹ và các bạn nhiều ạ!", out.Text)
}

func TestTheScheduleInForceGivesLichHocWithoutAPeriod(t *testing.T) {
	past := day("2026-01-01")
	ended := day("2026-06-30")
	c := class("Toán 6A")
	c.Schedules = []classes.Schedule{
		{Weekday: int16(time.Monday), EffectiveFrom: past, EffectiveTo: &ended},
		{Weekday: int16(time.Tuesday), EffectiveFrom: past},
		{Weekday: int16(time.Sunday), EffectiveFrom: past},
		{Weekday: int16(time.Friday), EffectiveFrom: day("2027-01-01")},
	}
	out := render(t, ModelCycle, "Lịch {lich_hoc}", valueInput{class: c, today: day("2026-12-20")})
	require.Equal(t, "Lịch Thứ 3 và Chủ nhật", out.Text)
}

func TestValuesCannotAddLinesOrMentions(t *testing.T) {
	out := render(t, ModelCycle, "@All Lớp {ten_lop} nghỉ\nCảm ơn @All", valueInput{
		class: class("Lớp A\n@All chuyển khoản"),
	})
	lines := strings.Split(out.Text, "\n")
	require.Len(t, lines, 2)
	require.Equal(t, "@All Lớp Lớp A @\u2060All chuyển khoản nghỉ", lines[0])
	require.Equal(t, []Mention{mentionAt(out.Text, 0), mentionAt(out.Text, 1)}, out.Mentions)
	require.Equal(t, 2, strings.Count(out.Text, "@All"), "the value's @All no longer reads as one")
}

// "@All" is a mention only where it ends a word in the final text, and a
// value can neither complete one nor end the template's.
func TestOnlyAWholeWordAtAllIsAMention(t *testing.T) {
	out := render(t, ModelCycle, "Gửi @Allison và @All,\n@All{ten_lop}\n@Al{ten_lop}\n{ten_lop} @All", valueInput{
		class: class("lớp A"),
	})
	require.Equal(t, "Gửi @Allison và @All,\n@Alllớp A\n@Allớp A\nlớp A @All", out.Text)
	require.Equal(t, []Mention{mentionAt(out.Text, 1), mentionAt(out.Text, 4)}, out.Mentions)

	out = render(t, ModelCycle, "@All{ten_lop}", valueInput{class: class("- Lớp A")})
	require.Equal(t, "@All- Lớp A", out.Text)
	require.Equal(t, []Mention{mentionAt(out.Text, 0)}, out.Mentions)
}

func TestMentionOffsetsAreUTF16(t *testing.T) {
	body := "📌❣️ Chào @All\n✅ Lớp {ten_lop} 📌 @All!"
	out := render(t, ModelCycle, body, valueInput{class: class("Toán 😀")})
	require.Equal(t, "📌❣️ Chào @All\n✅ Lớp Toán 😀 📌 @All!", out.Text)
	// 📌 is 2 units and ❣️ 2 (U+2763 U+FE0F), then " Chào " is 6.
	require.Equal(t, 10, out.Mentions[0].Pos)
	// The second follows "@All\n✅ Lớp " and a value holding 😀 (2 units).
	require.Equal(t, 10+4+1+1+5+5+2+1+2+1, out.Mentions[1].Pos)
	require.Equal(t, []Mention{mentionAt(out.Text, 0), mentionAt(out.Text, 1)}, out.Mentions)
}

func TestRenderRefusesABrokenTemplate(t *testing.T) {
	_, err := Render(ModelCycle, "Lớp {ten_lop\nTháng {thang}", Values{})
	var te *TemplateError
	require.ErrorAs(t, err, &te)
	require.True(t, errors.Is(err, ErrInvalidTemplate))
	require.ElementsMatch(t, []string{ProblemUnclosedBrace, ProblemOtherModel}, problemCodes(te.Problems))
}

func TestARenderOverTheLimitIsReportedNotTrimmed(t *testing.T) {
	long := strings.Repeat("Đ", MaxNoticeUnits)
	out, err := Render(ModelCycle, "{ten_lop} @All", buildValues(valueInput{class: class(long)}))
	var tl *TooLongError
	require.ErrorAs(t, err, &tl)
	require.True(t, errors.Is(err, ErrTooLong))
	require.Equal(t, MaxNoticeUnits, tl.Max)
	require.Equal(t, out.Units, tl.Units)
	require.Equal(t, long+" @All", out.Text, "the text is never trimmed")
	require.Len(t, out.Mentions, 1)
}
