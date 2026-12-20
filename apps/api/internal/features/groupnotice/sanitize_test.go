package groupnotice

import (
	"testing"

	"github.com/stretchr/testify/require"
	"golang.org/x/text/unicode/norm"
)

func TestSanitizeKeepsAValueOnOneLine(t *testing.T) {
	cases := map[string]string{
		"Lớp A\n@All chuyển khoản":    "Lớp A @\u2060All chuyển khoản",
		"  Toán\r\n6A\t\t":            "Toán 6A",
		"Văn\u2028 7\u2029B":          "Văn 7 B",
		"Anh\x00\x1b văn":             "Anh văn",
		"":                            "",
		" \n\t ":                      "",
		"@All@All":                    "@\u2060All@\u2060All",
		norm.NFD.String("Tiếng Việt"): "Tiếng Việt",
	}
	for in, want := range cases {
		got := Sanitize(in)
		require.Equal(t, want, got, "Sanitize(%q)", in)
		require.True(t, norm.NFC.IsNormalString(got))
	}
}

func TestSanitizeRemovesBidiControlsButNotJoiners(t *testing.T) {
	cases := map[string]string{
		"Lớp \u202eA 1.000.000\u202c đ":    "Lớp A 1.000.000 đ",
		"\u2066Toán\u2069 \u2067 6A\u2068": "Toán 6A",
		"Văn\u200e 7\u200f\u061c":          "Văn 7",
		"\u202a\u202b\u202dAnh văn":        "Anh văn",
		"@\u202eAll lớp":                   "@\u2060All lớp",
		"Lớp 👨\u200d👩\u200d👧 vui":          "Lớp 👨\u200d👩\u200d👧 vui",
		"Lớp\u2060A":                       "Lớp\u2060A",
		"\u202e":                           "",
		"Nhóm\u202e \u202e\u202e  bé":      "Nhóm bé",
	}
	for in, want := range cases {
		require.Equal(t, want, Sanitize(in), "Sanitize(%q)", in)
	}
}
