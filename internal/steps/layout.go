package steps

import (
	"strings"
	"unicode/utf8"
)

// Rich reports whether the output is a colour terminal.
func (v *View) Rich() bool { return v.scr.Rich }

// Header is the top of a command: the block Z mark with the title beside its
// middle and a dim detail beside its bottom, between two blank lines. Without
// a colour terminal it is the title and, when there is one, the detail, as
// plain lines.
func (v *View) Header(title, detail string) []string {
	if !v.scr.Rich {
		lines := []string{title}
		if detail != "" {
			lines = append(lines, detail)
		}
		return lines
	}
	m := v.cfg.Mark
	return []string{
		"",
		strings.TrimRight(v.cfg.Indent+v.Bold(m.Top), " "),
		strings.TrimRight(v.cfg.Indent+v.Bold(m.Mid)+m.Gap+v.Bold(title), " "),
		strings.TrimRight(v.cfg.Indent+v.Bold(m.Bottom)+m.Gap+v.Dim(detail), " "),
		"",
	}
}

// Row is a finished line that was never animated, for a list that is known
// at once, such as the checks of a diagnosis. The labels of one list share a
// column, width is the width of the widest one. Without a colour terminal the
// mark is a word, as in the plain step lines.
func (v *View) Row(st Status, label, detail string, width int) string {
	g, s := v.cfg.Glyphs, v.cfg.Style
	if !v.scr.Rich {
		m := v.cfg.PlainMarks
		mark := map[Status]string{OK: m.OK, Warn: m.Warn, Fail: m.Fail}[st]
		return strings.TrimRight(v.cfg.Indent+padRight(mark, v.markWidth())+" "+padRight(label, width)+v.cfg.RowGap+v.cfg.Gap+detail, " ")
	}
	glyph, colour := g.OK, s.OK
	switch st {
	case Warn:
		glyph, colour = g.Warn, s.Warn
	case Fail:
		glyph, colour = g.Fail, s.Fail
	case OK:
	}
	text := v.cfg.Indent + v.style(colour, glyph) + " " + padRight(label, width) + v.cfg.RowGap + v.cfg.Gap
	switch st {
	case OK:
		text += v.Dim(detail)
	case Warn:
		text += v.Warn(detail)
	case Fail:
		text += v.Failed(detail)
	}
	return strings.TrimRight(text, " ")
}

// Tail is a line under the step column: dim text and, after it, an emphasis
// such as a command to run. The hint of a check and the line that ends a
// command use it. Without a colour terminal it is the text alone, not indented.
func (v *View) Tail(text, emphasis string) string {
	if !v.scr.Rich {
		return text + emphasis
	}
	pad := utf8.RuneCountInString(v.cfg.Indent) + v.markWidth() + 1
	return strings.Repeat(" ", pad) + v.Dim(text) + v.Bold(emphasis)
}
