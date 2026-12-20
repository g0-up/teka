package groupnotice

import (
	"strings"
	"unicode/utf8"

	"teka/apps/api/internal/features/zalo/protocol"
)

// Mention is an @All mention of the rendered text: offset and length in
// UTF-16 code units, the form the Zalo send takes.
type Mention = protocol.Mention

// DroppedLine is a template line left out because a variable on it had no
// value. Line is 1-based in the normalised template.
type DroppedLine struct {
	Line     int    `json:"line"`
	Variable string `json:"variable"`
}

// Rendered is a template filled with values. Mentions come only from literal
// "@All" in the template that ends a word in the final Text (see
// protocol.MentionAllIn), never from a value, with offsets in the final Text.
type Rendered struct {
	Text     string
	Units    int
	Mentions []Mention
	Dropped  []DroppedLine
}

type renderedLine struct {
	text     string
	mentions []Mention // offsets within text
}

// Render fills body, a template of model m, with values. A line holding a
// variable whose value is empty is dropped whole; the blank lines left
// behind collapse to one, and leading and trailing blank lines go. A body
// with a structural problem (Validate) returns a *TemplateError. A result
// over MaxNoticeUnits returns a *TooLongError, with the full result still
// in Rendered so a preview can show it: the text is never trimmed.
func Render(m Model, body string, values Values) (Rendered, error) {
	body = Normalize(body)
	if problems := structuralProblems(Validate(m, body)); len(problems) > 0 {
		return Rendered{}, &TemplateError{Problems: problems}
	}
	var out Rendered
	var lines []renderedLine
	for i, line := range strings.Split(body, "\n") {
		rl, dropped := renderLine(parseLine(line), values)
		if dropped != "" {
			out.Dropped = append(out.Dropped, DroppedLine{Line: i + 1, Variable: dropped})
			continue
		}
		lines = append(lines, rl)
	}
	lines = tidyBlankLines(lines)

	var text strings.Builder
	units := 0
	for i, l := range lines {
		if i > 0 {
			text.WriteByte('\n')
			units++
		}
		for _, mention := range l.mentions {
			mention.Pos += units
			out.Mentions = append(out.Mentions, mention)
		}
		text.WriteString(l.text)
		units += protocol.UTF16Len(l.text)
	}
	out.Text = text.String()
	out.Units = units
	if units > MaxNoticeUnits {
		return out, &TooLongError{Units: units, Max: MaxNoticeUnits}
	}
	return out, nil
}

// renderLine writes one line, or reports the first variable with no value,
// which drops the line.
func renderLine(p parsedLine, values Values) (renderedLine, string) {
	texts := make([]string, len(p.segments))
	for i, s := range p.segments {
		if !s.isVar {
			texts[i] = s.text
			continue
		}
		texts[i] = Sanitize(values.lookup(s.text))
		if texts[i] == "" {
			return renderedLine{}, s.text
		}
	}

	var rl renderedLine
	var b strings.Builder
	units := 0
	for i, s := range p.segments {
		text := texts[i]
		if !s.isVar {
			rl.mentions = append(rl.mentions, literalMentions(text, firstRune(texts[i+1:]), units)...)
		}
		b.WriteString(text)
		units += protocol.UTF16Len(text)
	}
	rl.text = b.String()
	return rl, ""
}

// literalMentions finds the @All mentions of a literal segment starting at
// offset units of its line. next is what the line holds right after the
// segment, so "@All" at the segment's end followed by a value starting with
// a letter is not a mention, exactly as MentionAllIn reads the final text.
// A mention must lie wholly inside the literal: none comes from a value.
func literalMentions(literal, next string, offset int) []Mention {
	limit := protocol.UTF16Len(literal)
	var out []Mention
	for _, mention := range protocol.MentionAllIn(literal + next) {
		if mention.Pos+mention.Len > limit {
			continue
		}
		mention.Pos += offset
		out = append(out, mention)
	}
	return out
}

// firstRune is the first character of the texts joined, or "" when they are
// all empty.
func firstRune(texts []string) string {
	for _, t := range texts {
		if t != "" {
			_, size := utf8.DecodeRuneInString(t)
			return t[:size]
		}
	}
	return ""
}

// tidyBlankLines collapses runs of blank lines to one and trims blank lines
// at both ends. A blank line is written empty.
func tidyBlankLines(lines []renderedLine) []renderedLine {
	out := make([]renderedLine, 0, len(lines))
	for _, l := range lines {
		if strings.TrimSpace(l.text) == "" {
			if len(out) == 0 || out[len(out)-1].text == "" {
				continue
			}
			l = renderedLine{}
		}
		out = append(out, l)
	}
	for len(out) > 0 && out[len(out)-1].text == "" {
		out = out[:len(out)-1]
	}
	return out
}

// structuralProblems keeps the problems that stop a render. The template's
// own length is not one: only the rendered text's length counts.
func structuralProblems(problems []Problem) []Problem {
	var out []Problem
	for _, p := range problems {
		if p.Code != ProblemTooLong {
			out = append(out, p)
		}
	}
	return out
}
