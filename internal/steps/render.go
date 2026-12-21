package steps

import (
	"strings"
	"time"
	"unicode/utf8"
)

// richLines renders every step for the time now. After a failure the steps
// that never ran stay in the list as skipped.
func (v *View) richLines(now time.Time) []string {
	active := v.active()
	failed := v.failed()
	g := v.cfg.Glyphs
	out := make([]string, 0, len(v.steps))
	for i, s := range v.steps {
		switch {
		case s.finished:
			out = append(out, v.finishedLine(s, now))
		case failed:
			out = append(out, v.Dim(v.layout(g.Skipped, s.spec.Label, v.opts.Skipped)))
		case i == active:
			out = append(out, v.runningLine(s, now))
		default:
			out = append(out, v.Dim(v.layout(g.Pending, s.spec.Label, "")))
		}
	}
	return out
}

func (v *View) runningLine(s state, now time.Time) string {
	sp := v.cfg.Animation.Spinner
	n := 0
	if now.After(v.activeSince) {
		n = int(now.Sub(v.activeSince) / v.cfg.Animation.Tick)
	}
	detail := v.running
	if detail == "" {
		detail = v.Dim(s.spec.Running)
	}
	return v.layout(v.style(v.cfg.Style.Warn, sp[n%len(sp)]), s.spec.Label, detail)
}

func (v *View) finishedLine(s state, now time.Time) string {
	label := v.doneLabel(s)
	if s.status == Fail {
		return v.style(v.cfg.Style.Fail, v.layout(v.cfg.Glyphs.Fail, label, s.detail))
	}
	glyph, colour := v.cfg.Glyphs.OK, v.cfg.Style.OK
	if s.status == Warn {
		glyph, colour = v.cfg.Glyphs.Warn, v.cfg.Style.Warn
	}
	frames := v.cfg.Animation.Finish
	if n := int(now.Sub(s.at) / v.cfg.Animation.FinishFrame); n >= 0 && n < len(frames) {
		glyph, colour = frames[n], v.cfg.Style.Warn
	}
	return v.layout(v.style(colour, glyph), label, v.Dim(s.detail))
}

func (v *View) doneLabel(s state) string {
	if s.status != Fail && s.spec.DoneLabel != "" {
		return s.spec.DoneLabel
	}
	return s.spec.Label
}

// plainLine is the one line of a finished step without a colour terminal.
func (v *View) plainLine(s state) string {
	m := v.cfg.PlainMarks
	mark := map[Status]string{OK: m.OK, Warn: m.Warn, Fail: m.Fail}[s.status]
	return v.layout(padRight(mark, v.markWidth()), v.doneLabel(s), s.detail)
}

// layout puts the mark, the padded label and the detail in a line.
func (v *View) layout(mark, label, detail string) string {
	text := v.cfg.Indent + mark + " " + padRight(label, v.cfg.LabelWidth) + v.cfg.Gap + detail
	return strings.TrimRight(text, " ")
}

func padRight(s string, width int) string {
	if n := utf8.RuneCountInString(s); n < width {
		return s + strings.Repeat(" ", width-n)
	}
	return s
}

// markWidth is the width of the column in front of the labels.
func (v *View) markWidth() int {
	if v.scr.Rich {
		return utf8.RuneCountInString(v.cfg.Glyphs.OK)
	}
	m := v.cfg.PlainMarks
	return max(utf8.RuneCountInString(m.OK), utf8.RuneCountInString(m.Warn), utf8.RuneCountInString(m.Fail))
}
