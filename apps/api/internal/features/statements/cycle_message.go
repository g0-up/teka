package statements

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// Soft lines a cycle message may drop to fit, in the order they go.
const (
	SoftLineContact  = "contact"
	SoftLineThanks   = "thanks"
	SoftLineGreeting = "greeting"
)

// longestChargeNames caps how many names a too-long result points at.
const longestChargeNames = 3

// CycleCharge is one other charge on a cycle invoice. Quantity above 1 is
// printed as "q × unit = amount".
type CycleCharge struct {
	Name       string
	Quantity   int
	UnitAmount int64
	Amount     int64
}

// CycleLine is one signed adjustment of a cycle invoice printed by its
// name: a discount (negative) or a plain adjustment or refund (either sign).
type CycleLine struct {
	Name   string
	Amount int64
}

// CycleChild is one issued invoice of the cycle: Tuition is Sessions ×
// UnitPrice, Total is Tuition plus every charge, discount and other line, and
// Paid is what the center has recorded against it.
type CycleChild struct {
	StudentName string
	Sessions    int
	UnitPrice   int64
	Tuition     int64
	Charges     []CycleCharge
	Discounts   []CycleLine
	Others      []CycleLine
	Total       int64
	Paid        int64
	DueOn       time.Time
}

// Outstanding is what is still to pay on this invoice, never below zero.
func (c CycleChild) Outstanding() int64 {
	return max(c.Total-c.Paid, 0)
}

// PreviousCycle summarises the cycle before this one for the reminder line.
type PreviousCycle struct {
	CycleNo      int
	SessionCount int
	First        time.Time
	Last         time.Time
}

// TransferAccount is the center's account as a notice prints it.
type TransferAccount struct {
	BankName      string
	AccountNumber string
	AccountHolder string
}

// CycleNoticeInput is everything a cycle notice prints for one contact: the
// cycle itself, one entry per child of that contact in the class, and the
// center's transfer account (nil means the line is left out).
type CycleNoticeInput struct {
	ClassCode    string
	CycleNo      int
	SessionCount int
	Start        time.Time
	End          time.Time
	Weekdays     []time.Weekday
	Previous     *PreviousCycle
	Children     []CycleChild
	Transfer     *TransferAccount
}

// Total is the grand total over every child.
func (in CycleNoticeInput) Total() int64 {
	var sum int64
	for _, c := range in.Children {
		sum += c.Total
	}
	return sum
}

// Paid is what has been paid over every child.
func (in CycleNoticeInput) Paid() int64 {
	var sum int64
	for _, c := range in.Children {
		sum += c.Paid
	}
	return sum
}

// Remaining is the grand total less what has been paid, never below zero.
func (in CycleNoticeInput) Remaining() int64 {
	return max(in.Total()-in.Paid(), 0)
}

// DueOn is the earliest due date over every child; zero when there is none.
func (in CycleNoticeInput) DueOn() time.Time {
	var due time.Time
	for _, c := range in.Children {
		if !c.DueOn.IsZero() && (due.IsZero() || c.DueOn.Before(due)) {
			due = c.DueOn
		}
	}
	return due
}

// CycleMessage is a rendered cycle notice. Length counts characters, not
// bytes. TooLong means the text still exceeds the limit after every soft line
// was dropped; nothing else is ever cut, so such a message must not be sent.
// LongestCharges then names the longest charge and discount names, the lines
// a sender can shorten.
type CycleMessage struct {
	Text           string
	Length         int
	Trimmed        []string
	TooLong        bool
	LongestCharges []string
}

type cycleLine struct {
	text string
	soft string
}

var blankRun = regexp.MustCompile(`\n{3,}`)

// BuildCycle renders the tuition notice of one cycle for one contact.
func BuildCycle(in CycleNoticeInput, maxLen int) CycleMessage {
	kids := kidNames(in.Children)
	lines := []cycleLine{
		{text: fmt.Sprintf("[THÔNG BÁO HỌC PHÍ · %s · ĐỢT %d]", strings.ToUpper(in.ClassCode), in.CycleNo)},
		{text: fmt.Sprintf("Ba mẹ %s thân mến,", kids), soft: SoftLineGreeting},
	}
	if p := in.Previous; p != nil {
		lines = append(lines, cycleLine{text: fmt.Sprintf("Đợt %d vừa qua: %d buổi, %s → %s.",
			p.CycleNo, p.SessionCount, dayMonth(p.First), dayMonth(p.Last))})
	}
	lines = append(lines, cycleLine{text: cycleSentence(in)})
	for _, c := range in.Children {
		if c.Sessions < in.SessionCount {
			lines = append(lines, cycleLine{text: fmt.Sprintf("%s vào học giữa đợt nên tính %d buổi.",
				capitalize(kidName(c.StudentName)), c.Sessions)})
		}
	}
	lines = append(lines, cycleLine{})

	if len(in.Children) == 1 {
		lines = append(lines, moneyBlock(in.CycleNo, in.Children[0])...)
	} else {
		for _, c := range in.Children {
			lines = append(lines, cycleLine{text: c.StudentName + ":"})
			lines = append(lines, moneyBlock(in.CycleNo, c)...)
			lines = append(lines, cycleLine{text: "Cộng: " + formatMoney(c.Total)}, cycleLine{})
		}
	}

	lines = append(lines, cycleLine{text: "Tổng cần đóng: " + formatMoney(in.Total())})
	if paid := in.Paid(); paid > 0 {
		lines = append(lines,
			cycleLine{text: "Đã đóng: " + formatMoney(paid)},
			cycleLine{text: "Còn phải nộp: " + formatMoney(in.Remaining())})
	}
	if due := in.DueOn(); !due.IsZero() {
		lines = append(lines, cycleLine{text: fmt.Sprintf("Hạn đóng: %s.", weekdayDayMonth(due))})
	}
	if t := transferLine(in); t != "" {
		lines = append(lines, cycleLine{text: t})
	}
	lines = append(lines,
		cycleLine{},
		cycleLine{text: "Ba mẹ cần hỏi thêm xin nhắn lại tin này cho trung tâm.", soft: SoftLineContact},
		cycleLine{text: "Trung tâm cảm ơn ba mẹ nhiều ạ!", soft: SoftLineThanks},
	)
	return fit(lines, maxLen, []string{SoftLineContact, SoftLineThanks, SoftLineGreeting}, chargeNames(in.Children))
}

// BuildCycleReminder renders the overdue reminder of one cycle for one
// contact. Only children with something still to pay are named; today is
// the sender's calendar date, used for the days-overdue count.
func BuildCycleReminder(in CycleNoticeInput, today time.Time, maxLen int) CycleMessage {
	owed := make([]CycleChild, 0, len(in.Children))
	for _, c := range in.Children {
		if c.Outstanding() > 0 {
			owed = append(owed, c)
		}
	}
	if len(owed) == 0 {
		owed = in.Children
	}
	in.Children = owed
	kids := kidNames(owed)

	var remain int64
	for _, c := range owed {
		remain += c.Outstanding()
	}
	sentence := fmt.Sprintf("Ba mẹ %s thân mến, học phí Đợt %d của %s còn %s", kids, in.CycleNo, kids, formatMoney(remain))
	if due := in.DueOn(); !due.IsZero() {
		sentence += ", hạn đóng " + weekdayDayMonth(due)
		if days := daysBetween(due, today); days > 0 {
			sentence += fmt.Sprintf(" đã qua %d ngày", days)
		}
	}
	lines := []cycleLine{
		{text: fmt.Sprintf("[NHẮC HỌC PHÍ · %s · ĐỢT %d]", strings.ToUpper(in.ClassCode), in.CycleNo)},
		{text: sentence + "."},
	}
	if t := transferLine(in); t != "" {
		lines = append(lines, cycleLine{text: t})
	}
	lines = append(lines, cycleLine{text: "Trung tâm cảm ơn ba mẹ ạ!", soft: SoftLineThanks})
	return fit(lines, maxLen, []string{SoftLineThanks}, chargeNames(owed))
}

// fit drops soft lines in order until the text fits maxLen characters.
func fit(lines []cycleLine, maxLen int, order []string, names []string) CycleMessage {
	dropped := map[string]bool{}
	render := func() string {
		parts := make([]string, 0, len(lines))
		for _, l := range lines {
			if l.soft != "" && dropped[l.soft] {
				continue
			}
			parts = append(parts, l.text)
		}
		return strings.TrimSpace(blankRun.ReplaceAllString(strings.Join(parts, "\n"), "\n\n"))
	}
	text := render()
	trimmed := []string{}
	for _, soft := range order {
		if utf8.RuneCountInString(text) <= maxLen {
			break
		}
		dropped[soft] = true
		trimmed = append(trimmed, soft)
		text = render()
	}
	msg := CycleMessage{Text: text, Length: utf8.RuneCountInString(text), Trimmed: trimmed}
	if msg.Length > maxLen {
		msg.TooLong = true
		msg.LongestCharges = longest(names, longestChargeNames)
	}
	return msg
}

func moneyBlock(cycleNo int, c CycleChild) []cycleLine {
	out := []cycleLine{{text: fmt.Sprintf("• Học phí đợt %d: %d buổi × %s = %s",
		cycleNo, c.Sessions, groupDigits(c.UnitPrice), formatMoney(c.Tuition))}}
	for _, ch := range c.Charges {
		amount := formatMoney(ch.Amount)
		if ch.Quantity > 1 {
			amount = fmt.Sprintf("%d × %s = %s", ch.Quantity, groupDigits(ch.UnitAmount), amount)
		}
		out = append(out, cycleLine{text: fmt.Sprintf("• %s: %s", ch.Name, amount)})
	}
	for _, d := range c.Discounts {
		out = append(out, cycleLine{text: fmt.Sprintf("• %s: %s", d.Name, formatMoney(d.Amount))})
	}
	for _, o := range c.Others {
		out = append(out, cycleLine{text: fmt.Sprintf("• %s: %s", o.Name, formatSignedMoney(o.Amount))})
	}
	return out
}

func cycleSentence(in CycleNoticeInput) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Đợt %d gồm %d buổi, bắt đầu %s", in.CycleNo, in.SessionCount, weekdayDayMonth(in.Start))
	if days := weekdaysText(in.Weekdays); days != "" {
		b.WriteString(", học " + days)
	}
	fmt.Fprintf(&b, ", dự kiến kết thúc %s nếu không có buổi nghỉ thêm.", weekdayDayMonth(in.End))
	return b.String()
}

// formatTransferAccount is the one place that words the account in a notice.
func formatTransferAccount(a TransferAccount) string {
	return fmt.Sprintf("%s · STK %s · %s", a.BankName, a.AccountNumber, a.AccountHolder)
}

func transferLine(in CycleNoticeInput) string {
	if in.Transfer == nil {
		return ""
	}
	names := make([]string, 0, len(in.Children))
	for _, c := range in.Children {
		names = append(names, c.StudentName)
	}
	return fmt.Sprintf("Chuyển khoản: %s, nội dung “%s %s Đ%d”.",
		formatTransferAccount(*in.Transfer), joinVietnamese(names), strings.ToUpper(in.ClassCode), in.CycleNo)
}

// kidName lowercases a leading "Bé " so the name reads naturally mid-sentence.
func kidName(name string) string {
	if rest, ok := strings.CutPrefix(name, "Bé "); ok {
		return "bé " + rest
	}
	return name
}

func kidNames(children []CycleChild) string {
	names := make([]string, 0, len(children))
	for _, c := range children {
		names = append(names, kidName(c.StudentName))
	}
	return joinVietnamese(names)
}

// joinVietnamese joins "a", "a và b", "a, b và c".
func joinVietnamese(items []string) string {
	switch len(items) {
	case 0:
		return ""
	case 1:
		return items[0]
	}
	return strings.Join(items[:len(items)-1], ", ") + " và " + items[len(items)-1]
}

func capitalize(s string) string {
	r, size := utf8.DecodeRuneInString(s)
	if r == utf8.RuneError {
		return s
	}
	return string(unicode.ToUpper(r)) + s[size:]
}

var weekdayShort = [7]string{"CN", "T2", "T3", "T4", "T5", "T6", "T7"}

func dayMonth(t time.Time) string {
	return fmt.Sprintf("%02d/%02d", t.Day(), int(t.Month()))
}

func weekdayDayMonth(t time.Time) string {
	return weekdayShort[t.Weekday()] + " " + dayMonth(t)
}

// weekdaysText lists weekdays Monday first, Sunday last: "T2 và T5".
func weekdaysText(days []time.Weekday) string {
	seen := map[time.Weekday]bool{}
	ordered := make([]time.Weekday, 0, len(days))
	for _, d := range days {
		if d < time.Sunday || d > time.Saturday || seen[d] {
			continue
		}
		seen[d] = true
		ordered = append(ordered, d)
	}
	sort.Slice(ordered, func(i, j int) bool {
		return (ordered[i]+6)%7 < (ordered[j]+6)%7
	})
	names := make([]string, 0, len(ordered))
	for _, d := range ordered {
		names = append(names, weekdayShort[d])
	}
	return joinVietnamese(names)
}

// daysBetween counts calendar days from a to b, by date only.
func daysBetween(a, b time.Time) int {
	da := time.Date(a.Year(), a.Month(), a.Day(), 0, 0, 0, 0, time.UTC)
	db := time.Date(b.Year(), b.Month(), b.Day(), 0, 0, 0, 0, time.UTC)
	return int(db.Sub(da).Hours() / 24)
}

// groupDigits renders an amount with dot thousands separators and no unit.
func groupDigits(amount int64) string {
	return strings.TrimSuffix(formatMoney(amount), " đ")
}

func chargeNames(children []CycleChild) []string {
	var names []string
	for _, c := range children {
		for _, ch := range c.Charges {
			names = append(names, ch.Name)
		}
		for _, d := range c.Discounts {
			names = append(names, d.Name)
		}
		for _, o := range c.Others {
			names = append(names, o.Name)
		}
	}
	return names
}

// longest returns up to n distinct names, longest first.
func longest(names []string, n int) []string {
	seen := map[string]bool{}
	uniq := make([]string, 0, len(names))
	for _, name := range names {
		if name == "" || seen[name] {
			continue
		}
		seen[name] = true
		uniq = append(uniq, name)
	}
	sort.SliceStable(uniq, func(i, j int) bool {
		return utf8.RuneCountInString(uniq[i]) > utf8.RuneCountInString(uniq[j])
	})
	if len(uniq) > n {
		uniq = uniq[:n]
	}
	return uniq
}
