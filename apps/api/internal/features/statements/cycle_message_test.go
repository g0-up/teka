package statements

import (
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/stretchr/testify/require"
)

func day(s string) time.Time {
	t, err := time.Parse("2006-01-02", s)
	if err != nil {
		panic(err)
	}
	return t
}

func baseCycle() CycleNoticeInput {
	return CycleNoticeInput{
		ClassCode:    "TA3",
		CycleNo:      2,
		SessionCount: 8,
		Start:        day("2026-11-02"),
		End:          day("2026-11-26"),
		Weekdays:     []time.Weekday{time.Thursday, time.Monday},
		Children: []CycleChild{{
			StudentName: "Bé An",
			Sessions:    8,
			UnitPrice:   150000,
			Tuition:     1200000,
			Total:       1200000,
			DueOn:       day("2026-11-06"),
		}},
		Transfer: &TransferAccount{
			BankName: "Vietcombank", AccountNumber: "0123456789", AccountHolder: "Nguyễn Thị Hoa",
		},
	}
}

const wide = 10000

func TestBuildCyclePlain(t *testing.T) {
	got := BuildCycle(baseCycle(), wide)
	want := `[THÔNG BÁO HỌC PHÍ · TA3 · ĐỢT 2]
Ba mẹ bé An thân mến,
Đợt 2 gồm 8 buổi, bắt đầu T2 02/11, học T2 và T5, dự kiến kết thúc T5 26/11 nếu không có buổi nghỉ thêm.

• Học phí đợt 2: 8 buổi × 150.000 = 1.200.000 đ
Tổng cần đóng: 1.200.000 đ
Hạn đóng: T6 06/11.
Chuyển khoản: Vietcombank · STK 0123456789 · Nguyễn Thị Hoa, nội dung “Bé An TA3 Đ2”.

Ba mẹ cần hỏi thêm xin nhắn lại tin này cho trung tâm.
Trung tâm cảm ơn ba mẹ nhiều ạ!`
	require.Equal(t, want, got.Text)
	require.Equal(t, utf8.RuneCountInString(want), got.Length, "length counts characters, not bytes")
	require.Empty(t, got.Trimmed)
	require.False(t, got.TooLong)
}

func TestBuildCycleWithPreviousCycle(t *testing.T) {
	in := baseCycle()
	in.Previous = &PreviousCycle{CycleNo: 1, SessionCount: 8, First: day("2026-10-05"), Last: day("2026-10-29")}
	got := BuildCycle(in, wide)
	require.Contains(t, got.Text, "Ba mẹ bé An thân mến,\nĐợt 1 vừa qua: 8 buổi, 05/10 → 29/10.\nĐợt 2 gồm 8 buổi,")
}

func TestBuildCycleMidCycleJoiner(t *testing.T) {
	in := baseCycle()
	in.Children[0].Sessions = 6
	in.Children[0].Tuition = 900000
	in.Children[0].Total = 900000
	got := BuildCycle(in, wide)
	require.Contains(t, got.Text,
		"nếu không có buổi nghỉ thêm.\nBé An vào học giữa đợt nên tính 6 buổi.\n\n• Học phí đợt 2: 6 buổi × 150.000 = 900.000 đ\n")
}

func TestBuildCycleChargesAndDiscounts(t *testing.T) {
	in := baseCycle()
	c := &in.Children[0]
	c.Charges = []CycleCharge{
		{Name: "Giáo trình", Quantity: 2, UnitAmount: 75000, Amount: 150000},
		{Name: "Đồng phục", Quantity: 1, UnitAmount: 120000, Amount: 120000},
	}
	c.Discounts = []CycleLine{{Name: "Anh em học cùng", Amount: -50000}}
	c.Others = []CycleLine{{Name: "Bù buổi tháng trước", Amount: 30000}}
	c.Total = 1200000 + 150000 + 120000 - 50000 + 30000
	got := BuildCycle(in, wide)
	require.Contains(t, got.Text, `• Học phí đợt 2: 8 buổi × 150.000 = 1.200.000 đ
• Giáo trình: 2 × 75.000 = 150.000 đ
• Đồng phục: 120.000 đ
• Anh em học cùng: -50.000 đ
• Bù buổi tháng trước: +30.000 đ
Tổng cần đóng: 1.450.000 đ
Hạn đóng: T6 06/11.`)
}

func TestBuildCyclePartPaid(t *testing.T) {
	in := baseCycle()
	in.Children[0].Paid = 500000
	got := BuildCycle(in, wide)
	require.Contains(t, got.Text, "Tổng cần đóng: 1.200.000 đ\nĐã đóng: 500.000 đ\nCòn phải nộp: 700.000 đ\nHạn đóng:")
}

func TestBuildCycleOverpaidNeverNegative(t *testing.T) {
	in := baseCycle()
	in.Children[0].Paid = 1300000
	require.Contains(t, BuildCycle(in, wide).Text, "Còn phải nộp: 0 đ")
}

func TestBuildCycleTwoSiblings(t *testing.T) {
	in := baseCycle()
	in.Children = append(in.Children, CycleChild{
		StudentName: "Bé Bo",
		Sessions:    5,
		UnitPrice:   150000,
		Tuition:     750000,
		Discounts:   []CycleLine{{Name: "Anh em", Amount: -75000}},
		Total:       675000,
		Paid:        200000,
		DueOn:       day("2026-11-04"),
	})
	got := BuildCycle(in, wide)
	want := `[THÔNG BÁO HỌC PHÍ · TA3 · ĐỢT 2]
Ba mẹ bé An và bé Bo thân mến,
Đợt 2 gồm 8 buổi, bắt đầu T2 02/11, học T2 và T5, dự kiến kết thúc T5 26/11 nếu không có buổi nghỉ thêm.
Bé Bo vào học giữa đợt nên tính 5 buổi.

Bé An:
• Học phí đợt 2: 8 buổi × 150.000 = 1.200.000 đ
Cộng: 1.200.000 đ

Bé Bo:
• Học phí đợt 2: 5 buổi × 150.000 = 750.000 đ
• Anh em: -75.000 đ
Cộng: 675.000 đ

Tổng cần đóng: 1.875.000 đ
Đã đóng: 200.000 đ
Còn phải nộp: 1.675.000 đ
Hạn đóng: T4 04/11.
Chuyển khoản: Vietcombank · STK 0123456789 · Nguyễn Thị Hoa, nội dung “Bé An và Bé Bo TA3 Đ2”.

Ba mẹ cần hỏi thêm xin nhắn lại tin này cho trung tâm.
Trung tâm cảm ơn ba mẹ nhiều ạ!`
	require.Equal(t, want, got.Text)
	require.Equal(t, 1, strings.Count(got.Text, "Tổng cần đóng"), "one grand total")
}

func TestBuildCycleWithoutTransferAccount(t *testing.T) {
	in := baseCycle()
	in.Transfer = nil
	got := BuildCycle(in, wide)
	require.NotContains(t, got.Text, "Chuyển khoản")
	require.Contains(t, got.Text, "Hạn đóng: T6 06/11.\n\nBa mẹ cần hỏi thêm")
}

func TestBuildCycleTrimsSoftLinesInOrder(t *testing.T) {
	full := BuildCycle(baseCycle(), wide)
	contact := utf8.RuneCountInString("\nBa mẹ cần hỏi thêm xin nhắn lại tin này cho trung tâm.")
	thanks := utf8.RuneCountInString("\nTrung tâm cảm ơn ba mẹ nhiều ạ!")
	greeting := utf8.RuneCountInString("\nBa mẹ bé An thân mến,")

	got := BuildCycle(baseCycle(), full.Length-1)
	require.Equal(t, []string{SoftLineContact}, got.Trimmed)
	require.NotContains(t, got.Text, "Ba mẹ cần hỏi thêm")
	require.Contains(t, got.Text, "Trung tâm cảm ơn")
	require.Equal(t, full.Length-contact, got.Length)

	got = BuildCycle(baseCycle(), full.Length-contact-1)
	require.Equal(t, []string{SoftLineContact, SoftLineThanks}, got.Trimmed)
	require.NotContains(t, got.Text, "Trung tâm cảm ơn")
	require.Contains(t, got.Text, "thân mến")
	require.True(t, strings.HasSuffix(got.Text, "nội dung “Bé An TA3 Đ2”."), "the blank line before the dropped lines goes too")

	got = BuildCycle(baseCycle(), full.Length-contact-thanks-2)
	require.Equal(t, []string{SoftLineContact, SoftLineThanks, SoftLineGreeting}, got.Trimmed)
	require.NotContains(t, got.Text, "thân mến")
	require.False(t, got.TooLong)
	require.Equal(t, full.Length-contact-thanks-greeting-1, got.Length)
}

// A holder at its 80-character limit makes the transfer line long, yet it is
// a hard line: soft lines still go first and in the same order.
func TestBuildCycleLongHolderKeepsTransferLine(t *testing.T) {
	in := baseCycle()
	in.Transfer.AccountHolder = strings.Repeat("Ă", 80)
	full := BuildCycle(in, wide)
	line := "Chuyển khoản: Vietcombank · STK 0123456789 · " + strings.Repeat("Ă", 80) + ", nội dung “Bé An TA3 Đ2”."
	require.Contains(t, full.Text, line)

	got := BuildCycle(in, full.Length-1)
	require.Equal(t, []string{SoftLineContact}, got.Trimmed)
	require.Contains(t, got.Text, line)

	got = BuildCycle(in, 1)
	require.True(t, got.TooLong)
	require.Equal(t, []string{SoftLineContact, SoftLineThanks, SoftLineGreeting}, got.Trimmed)
	require.Contains(t, got.Text, line, "the transfer line is never cut")
}

func TestCycleHeaderTransferAccount(t *testing.T) {
	s := func(v string) *string { return &v }
	h := CycleHeader{TransferBankBIN: s("970436"), TransferAccountNumber: s("0123456789"), TransferAccountHolder: s("Hoa")}
	require.Equal(t, &TransferAccount{BankName: "Vietcombank", AccountNumber: "0123456789", AccountHolder: "Hoa"},
		h.transferAccount())

	h.TransferBankBIN = s("999999")
	require.Equal(t, "999999", h.transferAccount().BankName, "a BIN missing from the list prints as itself")

	h.TransferAccountHolder = nil
	require.Nil(t, h.transferAccount())
	require.Nil(t, CycleHeader{}.transferAccount())
}

func TestBuildCycleTooLongCutsNothing(t *testing.T) {
	in := baseCycle()
	in.Children[0].Charges = []CycleCharge{
		{Name: "Sách bài tập tiếng Anh nâng cao học kỳ một", Quantity: 1, UnitAmount: 90000, Amount: 90000},
		{Name: "Áo", Quantity: 1, UnitAmount: 100000, Amount: 100000},
	}
	in.Children[0].Discounts = []CycleLine{{Name: "Giảm cho học sinh đăng ký sớm", Amount: -40000}}
	in.Children[0].Total = 1350000
	got := BuildCycle(in, 200)
	require.True(t, got.TooLong)
	require.Equal(t, []string{SoftLineContact, SoftLineThanks, SoftLineGreeting}, got.Trimmed)
	require.Greater(t, got.Length, 200)
	for _, line := range []string{
		"• Sách bài tập tiếng Anh nâng cao học kỳ một: 90.000 đ",
		"• Áo: 100.000 đ",
		"• Giảm cho học sinh đăng ký sớm: -40.000 đ",
		"Tổng cần đóng: 1.350.000 đ",
	} {
		require.Contains(t, got.Text, line, "money lines are never cut")
	}
	require.Equal(t, []string{"Sách bài tập tiếng Anh nâng cao học kỳ một", "Giảm cho học sinh đăng ký sớm", "Áo"},
		got.LongestCharges)
}

func TestBuildCycleReminder(t *testing.T) {
	in := baseCycle()
	in.Children[0].Paid = 500000
	got := BuildCycleReminder(in, day("2026-11-16"), wide)
	want := `[NHẮC HỌC PHÍ · TA3 · ĐỢT 2]
Ba mẹ bé An thân mến, học phí Đợt 2 của bé An còn 700.000 đ, hạn đóng T6 06/11 đã qua 10 ngày.
Chuyển khoản: Vietcombank · STK 0123456789 · Nguyễn Thị Hoa, nội dung “Bé An TA3 Đ2”.
Trung tâm cảm ơn ba mẹ ạ!`
	require.Equal(t, want, got.Text)
	require.False(t, got.TooLong)
}

func TestBuildCycleReminderBeforeDueAndSiblingPaid(t *testing.T) {
	in := baseCycle()
	in.Transfer = nil
	in.Children = append(in.Children, CycleChild{
		StudentName: "Bé Bo", Sessions: 8, UnitPrice: 150000, Tuition: 1200000,
		Total: 1200000, Paid: 1200000, DueOn: day("2026-11-03"),
	})
	got := BuildCycleReminder(in, day("2026-11-06"), wide)
	require.Equal(t, `[NHẮC HỌC PHÍ · TA3 · ĐỢT 2]
Ba mẹ bé An thân mến, học phí Đợt 2 của bé An còn 1.200.000 đ, hạn đóng T6 06/11.
Trung tâm cảm ơn ba mẹ ạ!`, got.Text, "a fully paid sibling is left out, and an unexpired due date has no overdue count")

	short := BuildCycleReminder(in, day("2026-11-06"), got.Length-1)
	require.Equal(t, []string{SoftLineThanks}, short.Trimmed)
	require.NotContains(t, short.Text, "cảm ơn")
}

func TestWeekdaysTextOrdersMondayFirst(t *testing.T) {
	require.Equal(t, "T2, T4 và CN", weekdaysText([]time.Weekday{time.Sunday, time.Wednesday, time.Monday, time.Monday}))
	require.Empty(t, weekdaysText(nil))
}
