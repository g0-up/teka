package groupnotice

import (
	"fmt"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"

	"teka/apps/api/internal/features/zalo/protocol"
)

// Problem codes of Validate.
const (
	ProblemBlank            = "blank"
	ProblemTooLong          = "too_long"
	ProblemUnknownVariable  = "unknown_variable"
	ProblemOtherModel       = "other_model_variable"
	ProblemUnclosedBrace    = "unclosed_brace"
	ProblemInvalidCharacter = "invalid_character"
)

// Problem is one reason a template cannot be saved or rendered. Line is
// 1-based; 0 means the body as a whole. Variable names the key at fault.
type Problem struct {
	Line     int    `json:"line"`
	Code     string `json:"code"`
	Variable string `json:"variable,omitempty"`
	Message  string `json:"message"`
}

// Normalize is the form a template is stored and rendered in: NFC, so a
// mention offset computed here holds for the exact string sent, and LF line
// ends only.
func Normalize(body string) string {
	body = strings.ReplaceAll(body, "\r\n", "\n")
	body = strings.ReplaceAll(body, "\r", "\n")
	return norm.NFC.String(body)
}

// segment is a run of literal text, or a {key} reference when isVar is set.
type segment struct {
	text  string
	isVar bool
}

// parsedLine is one template line split into segments, with the problems
// its braces raise.
type parsedLine struct {
	segments []segment
	unclosed bool
}

// parseLine splits a line at {key} references. A "{" with no "}" before the
// next "{" or the end of the line is unclosed and kept as literal text; a
// lone "}" is literal.
func parseLine(line string) parsedLine {
	var out parsedLine
	var lit strings.Builder
	for i := 0; i < len(line); {
		if line[i] != '{' {
			lit.WriteByte(line[i])
			i++
			continue
		}
		end := strings.IndexAny(line[i+1:], "{}")
		if end < 0 || line[i+1+end] == '{' {
			out.unclosed = true
			lit.WriteByte('{')
			i++
			continue
		}
		if lit.Len() > 0 {
			out.segments = append(out.segments, segment{text: lit.String()})
			lit.Reset()
		}
		out.segments = append(out.segments, segment{text: line[i+1 : i+1+end], isVar: true})
		i += end + 2
	}
	if lit.Len() > 0 {
		out.segments = append(out.segments, segment{text: lit.String()})
	}
	return out
}

// Validate reports every problem of body as a template for model, each with
// its line: a blank body, one longer than MaxNoticeUnits, an unknown key, a
// key of the other model, an unclosed brace, and a control character other
// than a line break or a tab. The body is normalised first, as on save.
func Validate(m Model, body string) []Problem {
	body = Normalize(body)
	var problems []Problem
	if strings.TrimSpace(body) == "" {
		return []Problem{{Code: ProblemBlank, Message: "Nội dung mẫu đang trống"}}
	}
	if n := protocol.UTF16Len(body); n > MaxNoticeUnits {
		problems = append(problems, Problem{Code: ProblemTooLong,
			Message: fmt.Sprintf("Mẫu dài %d ký tự, tối đa %d", n, MaxNoticeUnits)})
	}
	for i, line := range strings.Split(body, "\n") {
		n := i + 1
		if strings.ContainsFunc(line, invalidTemplateRune) {
			problems = append(problems, Problem{Line: n, Code: ProblemInvalidCharacter,
				Message: "Dòng có ký tự điều khiển không hợp lệ"})
		}
		p := parseLine(line)
		if p.unclosed {
			problems = append(problems, Problem{Line: n, Code: ProblemUnclosedBrace,
				Message: "Thiếu dấu } để đóng biến"})
		}
		for _, s := range p.segments {
			if !s.isVar || allowed(m, s.text) {
				continue
			}
			problems = append(problems, variableProblem(n, s.text))
		}
	}
	return problems
}

func variableProblem(line int, key string) Problem {
	if owner, ok := modelOnly(key); ok {
		msg := "Biến chỉ dùng cho lớp thu theo đợt"
		if owner == ModelPerSession {
			msg = "Biến chỉ dùng cho lớp thu theo buổi"
		}
		return Problem{Line: line, Code: ProblemOtherModel, Variable: key, Message: msg}
	}
	return Problem{Line: line, Code: ProblemUnknownVariable, Variable: key,
		Message: fmt.Sprintf("Không có biến {%s}", key)}
}

// invalidTemplateRune is a control character a template may not hold. A
// line break never reaches it (lines are split first); a tab is allowed.
func invalidTemplateRune(r rune) bool {
	return r != '\t' && unicode.IsControl(r)
}
