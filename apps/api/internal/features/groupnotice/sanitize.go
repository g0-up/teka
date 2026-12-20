package groupnotice

import (
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// wordJoiner splits a literal "@All" inside a value without a visible change,
// so the text never reads as a mention.
const wordJoiner = "\u2060"

// Sanitize makes a substituted value one line: control characters (CR, LF,
// tab, NUL and the rest) and the Unicode line and paragraph separators become
// spaces, bidirectional controls are removed, runs of white space collapse to
// one space, and the ends are trimmed. A literal "@All" is broken with a word
// joiner. Values come from fields other staff can edit, such as the class
// name, so none of them may add a line, hide a line the template drops,
// reorder how the text around it reads, or pass for a mention.
func Sanitize(value string) string {
	value = strings.Map(func(r rune) rune {
		switch {
		case isBidiControl(r):
			return -1
		case unicode.IsControl(r) || r == '\u2028' || r == '\u2029':
			return ' '
		}
		return r
	}, norm.NFC.String(value))
	value = strings.Join(strings.Fields(value), " ")
	return strings.ReplaceAll(value, "@All", "@"+wordJoiner+"All")
}

// isBidiControl reports the characters that change the display order of the
// text around them: the Arabic letter mark, the LTR and RTL marks, the
// embeddings and overrides (U+202A to U+202E) and the isolates (U+2066 to
// U+2069). The zero width joiner of emoji sequences and the word joiner are
// not among them.
func isBidiControl(r rune) bool {
	switch {
	case r == '\u061C', r == '\u200E', r == '\u200F':
		return true
	case r >= '\u202A' && r <= '\u202E':
		return true
	case r >= '\u2066' && r <= '\u2069':
		return true
	}
	return false
}
