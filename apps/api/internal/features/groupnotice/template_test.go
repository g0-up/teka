package groupnotice

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"golang.org/x/text/unicode/norm"
)

func problemCodes(problems []Problem) []string {
	codes := make([]string, 0, len(problems))
	for _, p := range problems {
		codes = append(codes, p.Code)
	}
	return codes
}

func TestValidateReportsEachProblemWithItsLine(t *testing.T) {
	cases := []struct {
		name     string
		model    Model
		body     string
		line     int
		code     string
		variable string
	}{
		{"unknown key", ModelCycle, "Xin chào\nLớp {ten_hoc_sinh}", 2, ProblemUnknownVariable, "ten_hoc_sinh"},
		{"cycle key in a per-session template", ModelPerSession, "Đợt {dot_so}", 1, ProblemOtherModel, "dot_so"},
		{"per-session key in a cycle template", ModelCycle, "\n\nTháng {thang}", 3, ProblemOtherModel, "thang"},
		{"unclosed brace", ModelCycle, "Lớp {ten_lop", 1, ProblemUnclosedBrace, ""},
		{"control character", ModelCycle, "Lớp\x00 {ten_lop}", 1, ProblemInvalidCharacter, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			problems := Validate(tc.model, tc.body)
			require.Len(t, problems, 1, "%+v", problems)
			require.Equal(t, tc.code, problems[0].Code)
			require.Equal(t, tc.line, problems[0].Line)
			require.Equal(t, tc.variable, problems[0].Variable)
			require.NotEmpty(t, problems[0].Message)
		})
	}
}

func TestValidateRejectsABlankBody(t *testing.T) {
	for _, body := range []string{"", "  \n\t\r\n "} {
		require.Equal(t, []string{ProblemBlank}, problemCodes(Validate(ModelCycle, body)))
	}
}

func TestValidateCountsLengthInUTF16Units(t *testing.T) {
	require.Empty(t, Validate(ModelCycle, strings.Repeat("a", MaxNoticeUnits)))
	problems := Validate(ModelCycle, strings.Repeat("a", MaxNoticeUnits+1))
	require.Equal(t, []string{ProblemTooLong}, problemCodes(problems))
	require.Zero(t, problems[0].Line)

	// An emoji outside the BMP is two units, so 1000 of them plus one letter
	// is over the limit though it is 1001 runes.
	require.Equal(t, []string{ProblemTooLong},
		problemCodes(Validate(ModelCycle, strings.Repeat("📌", MaxNoticeUnits/2)+"a")))
}

func TestValidateReportsEveryProblemAtOnce(t *testing.T) {
	body := strings.Join([]string{
		"Lớp {ten_lop} {khong_co}",
		"Tháng {thang}",
		"Hạn {han_dong",
		strings.Repeat("x", MaxNoticeUnits),
	}, "\n")
	problems := Validate(ModelCycle, body)
	require.ElementsMatch(t,
		[]string{ProblemTooLong, ProblemUnknownVariable, ProblemOtherModel, ProblemUnclosedBrace},
		problemCodes(problems))
}

func TestBraceRules(t *testing.T) {
	// A brace that never closes stays literal and is reported once, also when
	// another variable opens before it would close.
	problems := Validate(ModelCycle, "{ten_lop {ma_lop}")
	require.Equal(t, []string{ProblemUnclosedBrace}, problemCodes(problems))

	// A closing brace alone is plain text.
	require.Empty(t, Validate(ModelCycle, "Giá} {ten_lop}"))
}

func TestNormalizeMakesNFCAndLFOnly(t *testing.T) {
	nfd := norm.NFD.String("Thông báo học phí\r\nLớp {ten_lop}\rHết")
	require.NotEqual(t, norm.NFC.String(nfd), nfd, "the fixture must really be decomposed")
	got := Normalize(nfd)
	require.True(t, norm.NFC.IsNormalString(got))
	require.Equal(t, "Thông báo học phí\nLớp {ten_lop}\nHết", got)
}

func TestTheSystemTemplatesAreValid(t *testing.T) {
	for _, m := range Models {
		body := DefaultTemplate(m)
		require.Empty(t, Validate(m, body), "model %s", m)
		require.Equal(t, Normalize(body), body, "model %s is stored normalised", m)
		require.Contains(t, body, "@All")
	}
}

func TestCatalogMatchesModelOwnership(t *testing.T) {
	for _, m := range Models {
		for _, v := range Catalog(m) {
			require.True(t, allowed(m, v.Key))
			require.NotEmpty(t, v.Label)
			if owner, only := modelOnly(v.Key); only {
				require.Equal(t, m, owner)
			}
		}
	}
	require.False(t, allowed(ModelPerSession, KeyDotSo))
	require.False(t, allowed(ModelCycle, KeyThang))
}

func TestParseModel(t *testing.T) {
	m, ok := ParseModel("cycle")
	require.True(t, ok)
	require.Equal(t, ModelCycle, m)
	m, ok = ParseModel("per_session")
	require.True(t, ok)
	require.Equal(t, ModelPerSession, m)
	_, ok = ParseModel("monthly")
	require.False(t, ok)
}
