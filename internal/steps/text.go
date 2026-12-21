package steps

import (
	"strings"
	"unicode/utf8"
)

// style wraps s in an escape sequence, a plain output has none.
func (v *View) style(seq, s string) string {
	if !v.scr.Rich || seq == "" || s == "" {
		return s
	}
	return seq + s + v.cfg.Style.Reset
}

// Dim styles text for a caller that builds its own lines around the steps. On
// a plain output it returns the text unchanged.
func (v *View) Dim(s string) string { return v.style(v.cfg.Style.Dim, s) }

// Bold makes text stand out, like Dim it does nothing on a plain output.
func (v *View) Bold(s string) string { return v.style(v.cfg.Style.Bold, s) }

// Warn styles text like a step that ended with a note.
func (v *View) Warn(s string) string { return v.style(v.cfg.Style.Warn, s) }

// Failed styles s like a failed step.
func (v *View) Failed(s string) string { return v.style(v.cfg.Style.Fail, s) }

// Bar draws a progress bar for a fraction between 0 and 1.
func (v *View) Bar(frac float64) string {
	frac = min(max(frac, 0), 1)
	filled := int(frac * float64(v.cfg.Bar.Width))
	return strings.Repeat(v.cfg.Bar.Filled, filled) + v.Dim(strings.Repeat(v.cfg.Bar.Empty, v.cfg.Bar.Width-filled))
}

// Continuation indents text under the detail column of the step lines.
func (v *View) Continuation(text string) string {
	pad := utf8.RuneCountInString(v.cfg.Indent) + v.markWidth() + 1 + v.cfg.LabelWidth + utf8.RuneCountInString(v.cfg.Gap)
	return strings.Repeat(" ", pad) + v.Dim(text)
}

// Note is a line with the warning symbol, below the steps. The emphasis, for
// example a command to run, stands out at the end.
func (v *View) Note(text, emphasis string) string {
	return v.cfg.Indent + v.Warn(v.cfg.Glyphs.Warn) + " " + text + v.Bold(emphasis)
}
