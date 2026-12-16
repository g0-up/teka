package statements

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"
)

func loadGolden(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", name+".golden"))
	if err != nil {
		t.Fatalf("read golden %s: %v", name, err)
	}
	return string(data)
}

// assertTotalLastAndNoLink checks the message ends on the amount still to
// pay, never on a gross total, and carries no link anywhere: parents no
// longer receive a statement URL.
func assertTotalLastAndNoLink(t *testing.T, text string) {
	t.Helper()
	lines := strings.Split(text, "\n")
	last := lines[len(lines)-1]
	if !strings.HasPrefix(last, "Còn phải nộp: ") {
		t.Fatalf("expected the amount to pay last, got %q", last)
	}
	if strings.Contains(text, "Tổng cộng") {
		t.Fatalf("the message must not print a gross total, got %q", text)
	}
	if strings.Contains(text, "http") || strings.Contains(text, "Chi tiết") {
		t.Fatalf("message must carry no link, got %q", text)
	}
}

func TestBuildOneChildNoAbsences(t *testing.T) {
	in := MessageInput{
		ContactName: "Chị Lan",
		PeriodLabel: "08/2025",
		Children: []ChildSummary{
			{StudentName: "An", BillableCount: 8, AbsentCount: 0, Amount: 800000},
		},
		Outstanding: 800000,
	}

	text, collapsed := Build(in, 1000)

	if collapsed {
		t.Fatal("expected no collapse")
	}
	if want := loadGolden(t, "one_child_no_absences"); text != want {
		t.Fatalf("text mismatch:\ngot:  %q\nwant: %q", text, want)
	}
	assertTotalLastAndNoLink(t, text)
}

func TestBuildOneChildWithAbsences(t *testing.T) {
	in := MessageInput{
		ContactName: "Chị Lan",
		PeriodLabel: "08/2025",
		Children: []ChildSummary{
			{StudentName: "Bình", BillableCount: 6, AbsentCount: 2, Amount: 600000},
		},
		Outstanding: 600000,
	}

	text, collapsed := Build(in, 1000)

	if collapsed {
		t.Fatal("expected no collapse")
	}
	if want := loadGolden(t, "one_child_with_absences"); text != want {
		t.Fatalf("text mismatch:\ngot:  %q\nwant: %q", text, want)
	}
	assertTotalLastAndNoLink(t, text)
}

func TestBuildTwoChildren(t *testing.T) {
	in := MessageInput{
		ContactName: "Chị Lan",
		PeriodLabel: "08/2025",
		Children: []ChildSummary{
			{StudentName: "An", BillableCount: 8, AbsentCount: 0, Amount: 800000},
			{StudentName: "Bình", BillableCount: 6, AbsentCount: 2, Amount: 600000},
		},
		Outstanding: 1400000,
	}

	text, collapsed := Build(in, 1000)

	if collapsed {
		t.Fatal("expected no collapse")
	}
	if want := loadGolden(t, "two_children"); text != want {
		t.Fatalf("text mismatch:\ngot:  %q\nwant: %q", text, want)
	}
	assertTotalLastAndNoLink(t, text)
}

// TestBuildWithoutPriorDebtPrintsNoPriorLine pins that a family settled on
// every earlier period gets neither a prior-debt nor a credit line, and the
// amount to pay is this period's own outstanding.
func TestBuildWithoutPriorDebtPrintsNoPriorLine(t *testing.T) {
	in := MessageInput{
		ContactName: "Anh Minh",
		PeriodLabel: "08/2025",
		Children:    []ChildSummary{{StudentName: "Chi", BillableCount: 4, AbsentCount: 0, Amount: 400000}},
		Outstanding: 400000,
	}

	text, _ := Build(in, 1000)

	if want := loadGolden(t, "no_prior_debt"); text != want {
		t.Fatalf("text mismatch:\ngot:  %q\nwant: %q", text, want)
	}
	if strings.Contains(text, "Nợ cũ") || strings.Contains(text, "Nợ kỳ trước") || strings.Contains(text, "Đang dư") {
		t.Fatal("a family with no prior balance must get no prior-balance line")
	}
	assertTotalLastAndNoLink(t, text)
}

func TestBuildNegativeAdjustment(t *testing.T) {
	in := MessageInput{
		ContactName:     "Chị Lan",
		PeriodLabel:     "08/2025",
		Children:        []ChildSummary{{StudentName: "An", BillableCount: 8, AbsentCount: 0, Amount: 800000}},
		AdjustmentTotal: -50000,
		Outstanding:     750000,
	}

	text, _ := Build(in, 1000)

	if want := loadGolden(t, "negative_adjustment"); text != want {
		t.Fatalf("text mismatch:\ngot:  %q\nwant: %q", text, want)
	}
	if !strings.Contains(text, "Điều chỉnh: -50.000 đ") {
		t.Fatal("expected negative adjustment sign preserved")
	}
	assertTotalLastAndNoLink(t, text)
}

func TestBuildPositiveAdjustment(t *testing.T) {
	in := MessageInput{
		ContactName:     "Chị Lan",
		PeriodLabel:     "08/2025",
		Children:        []ChildSummary{{StudentName: "An", BillableCount: 8, AbsentCount: 0, Amount: 800000}},
		AdjustmentTotal: 50000,
		Outstanding:     850000,
	}

	text, _ := Build(in, 1000)

	if want := loadGolden(t, "positive_adjustment"); text != want {
		t.Fatalf("text mismatch:\ngot:  %q\nwant: %q", text, want)
	}
	if !strings.Contains(text, "Điều chỉnh: +50.000 đ") {
		t.Fatal("expected explicit plus sign on positive adjustment")
	}
	assertTotalLastAndNoLink(t, text)
}

func fiveChildrenInput() MessageInput {
	return MessageInput{
		ContactName: "Chị Lan",
		PeriodLabel: "08/2025",
		Children: []ChildSummary{
			{StudentName: "An", BillableCount: 8, AbsentCount: 0, Amount: 800000},
			{StudentName: "Bình", BillableCount: 6, AbsentCount: 2, Amount: 600000},
			{StudentName: "Chi", BillableCount: 8, AbsentCount: 0, Amount: 800000},
			{StudentName: "Dũng", BillableCount: 7, AbsentCount: 1, Amount: 700000},
			{StudentName: "Em", BillableCount: 8, AbsentCount: 0, Amount: 800000},
		},
		Outstanding: 3700000,
	}
}

func TestBuildUnderMaxLenStaysUncollapsed(t *testing.T) {
	in := fiveChildrenInput()

	text, collapsed := Build(in, 1000)

	if collapsed {
		t.Fatal("expected no collapse when text fits maxLen")
	}
	if want := loadGolden(t, "collapse_full"); text != want {
		t.Fatalf("text mismatch:\ngot:  %q\nwant: %q", text, want)
	}
	assertTotalLastAndNoLink(t, text)
}

func TestBuildOverMaxLenCollapses(t *testing.T) {
	in := fiveChildrenInput()

	full, _ := Build(in, 1000)
	text, collapsed := Build(in, 150)

	if !collapsed {
		t.Fatal("expected collapse when text exceeds maxLen")
	}
	if len(full) <= 150 {
		t.Fatalf("test setup invalid: full text must exceed maxLen, got len %d", len(full))
	}
	if want := loadGolden(t, "collapsed"); text != want {
		t.Fatalf("text mismatch:\ngot:  %q\nwant: %q", text, want)
	}
	if !strings.Contains(text, "5 bạn, tổng 37 buổi học") {
		t.Fatal("expected collapsed per-child summary line")
	}
	// The amount to pay must survive collapse.
	if !strings.Contains(text, "Còn phải nộp: 3.700.000 đ") {
		t.Fatal("expected the amount to pay to survive collapse")
	}
	assertTotalLastAndNoLink(t, text)
}

func TestBuildWithPriorDebtAddsItToTheAmountToPay(t *testing.T) {
	in := MessageInput{
		ContactName:      "Anh Minh",
		PeriodLabel:      "11/2026",
		Children:         []ChildSummary{{StudentName: "Chi", BillableCount: 4, AbsentCount: 0, Amount: 400000}},
		Outstanding:      400000,
		PriorOutstanding: 500000,
	}

	text, _ := Build(in, 1000)

	if want := loadGolden(t, "prior_debt"); text != want {
		t.Fatalf("text mismatch:\ngot:  %q\nwant: %q", text, want)
	}
	assertTotalLastAndNoLink(t, text)
}

func TestBuildWithPriorCreditSubtractsIt(t *testing.T) {
	in := MessageInput{
		ContactName:      "Anh Minh",
		PeriodLabel:      "11/2026",
		Children:         []ChildSummary{{StudentName: "Chi", BillableCount: 4, AbsentCount: 0, Amount: 400000}},
		Outstanding:      400000,
		PriorOutstanding: -150000,
	}

	text, _ := Build(in, 1000)

	if want := loadGolden(t, "prior_credit"); text != want {
		t.Fatalf("text mismatch:\ngot:  %q\nwant: %q", text, want)
	}
	if strings.Contains(text, "Nợ kỳ trước") {
		t.Fatal("a credit must not be printed as prior debt")
	}
	assertTotalLastAndNoLink(t, text)
}

func TestBuildCreditLargerThanWhatIsOwedLeavesNothingToPay(t *testing.T) {
	in := MessageInput{
		ContactName:      "Anh Minh",
		PeriodLabel:      "11/2026",
		Children:         []ChildSummary{{StudentName: "Chi", BillableCount: 4, AbsentCount: 0, Amount: 400000}},
		Outstanding:      400000,
		PriorOutstanding: -600000,
	}

	text, _ := Build(in, 1000)

	if !strings.Contains(text, "Đang dư: 600.000 đ") {
		t.Fatalf("expected the credit line, got %q", text)
	}
	if !strings.HasSuffix(text, "Còn phải nộp: 0 đ") {
		t.Fatalf("a credit covering the period must leave 0 to pay, got %q", text)
	}
}

// TestBuildPartiallyPaidPeriodAsksOnlyForTheRest pins the reason the last
// line is the amount to pay: a family that already paid part of this
// period must not be asked for the period's gross total again.
func TestBuildPartiallyPaidPeriodAsksOnlyForTheRest(t *testing.T) {
	in := MessageInput{
		ContactName: "Chị Lan",
		PeriodLabel: "11/2026",
		Children:    []ChildSummary{{StudentName: "An", BillableCount: 12, AbsentCount: 0, Amount: 1200000}},
		Outstanding: 200000,
	}

	text, _ := Build(in, 1000)

	if want := loadGolden(t, "partially_paid"); text != want {
		t.Fatalf("text mismatch:\ngot:  %q\nwant: %q", text, want)
	}
	if strings.Contains(text, "Còn phải nộp: 1.200.000 đ") {
		t.Fatal("the amount to pay must exclude what was already paid")
	}
	assertTotalLastAndNoLink(t, text)
}

// TestBuildPriorDebtOnlyFamily covers a family whose child left: no child
// is billed this period, yet the earlier debt is still asked for.
func TestBuildPriorDebtOnlyFamily(t *testing.T) {
	in := MessageInput{
		ContactName:      "Chị Hoa",
		PeriodLabel:      "11/2026",
		PriorOutstanding: 100000,
	}

	full, collapsed := Build(in, 1000)
	if collapsed {
		t.Fatal("expected no collapse")
	}
	if want := loadGolden(t, "prior_debt_only"); full != want {
		t.Fatalf("text mismatch:\ngot:  %q\nwant: %q", full, want)
	}
	assertTotalLastAndNoLink(t, full)

	// Even forced to collapse, a family with no children gets no
	// "0 bạn" summary line.
	short, _ := Build(in, 10)
	if strings.Contains(short, "0 bạn") || short != full {
		t.Fatalf("collapse must not add a summary line without children, got %q", short)
	}
}

func TestBuildCollapseKeepsPriorDebtAndAmountToPay(t *testing.T) {
	in := fiveChildrenInput()
	in.PriorOutstanding = 300000

	text, collapsed := Build(in, 150)

	if !collapsed {
		t.Fatal("expected collapse when text exceeds maxLen")
	}
	if want := loadGolden(t, "collapsed_prior_debt"); text != want {
		t.Fatalf("text mismatch:\ngot:  %q\nwant: %q", text, want)
	}
	assertTotalLastAndNoLink(t, text)
}

func TestFormatMoneyGrouping(t *testing.T) {
	cases := map[int64]string{
		0:       "0 đ",
		800000:  "800.000 đ",
		1000:    "1.000 đ",
		1234567: "1.234.567 đ",
		-50000:  "-50.000 đ",
	}
	for amount, want := range cases {
		if got := formatMoney(amount); got != want {
			t.Errorf("formatMoney(%d) = %q, want %q", amount, got, want)
		}
	}
}

func TestFormatSignedMoney(t *testing.T) {
	if got := formatSignedMoney(50000); got != "+50.000 đ" {
		t.Errorf("formatSignedMoney(50000) = %q", got)
	}
	if got := formatSignedMoney(-50000); got != "-50.000 đ" {
		t.Errorf("formatSignedMoney(-50000) = %q", got)
	}
}

// The limit is a character limit: Vietnamese text whose character count fits
// must not collapse just because its UTF-8 encoding takes more bytes.
func TestBuildMeasuresLengthInCharacters(t *testing.T) {
	in := fiveChildrenInput()
	full, _ := Build(in, 0)
	chars := utf8.RuneCountInString(full)
	if len(full) <= chars {
		t.Fatalf("test setup invalid: text must take more bytes (%d) than characters (%d)", len(full), chars)
	}

	text, collapsed := Build(in, chars)
	if collapsed {
		t.Fatalf("expected no collapse for %d characters (%d bytes) under a %d-character limit", chars, len(full), chars)
	}
	if text != full {
		t.Fatalf("text mismatch:\ngot:  %q\nwant: %q", text, full)
	}
}

func TestBuildLengthBoundary(t *testing.T) {
	in := fiveChildrenInput()
	full, _ := Build(in, 0)
	chars := utf8.RuneCountInString(full)

	if _, collapsed := Build(in, chars); collapsed {
		t.Fatalf("exactly maxLen characters must not collapse (maxLen %d)", chars)
	}
	text, collapsed := Build(in, chars-1)
	if !collapsed {
		t.Fatalf("one character over maxLen must collapse (maxLen %d)", chars-1)
	}
	if want := loadGolden(t, "collapsed"); text != want {
		t.Fatalf("collapsed text mismatch:\ngot:  %q\nwant: %q", text, want)
	}
}
