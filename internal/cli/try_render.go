package cli

import (
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/lukassto/zaslon/internal/banner"
	"github.com/lukassto/zaslon/internal/try"
)

// painter colours one word of the table. The plain painter returns the text
// unchanged: it is used when NO_COLOR is set, the output is not a terminal or
// the terminal announces no colour, the same rule as the start screen.
type painter interface {
	paint(verdict, text string) string
}

type plainPainter struct{}

func (plainPainter) paint(_, text string) string { return text }

// ansiPainter uses the basic 8 colours, which every colour terminal knows.
type ansiPainter struct{}

func (ansiPainter) paint(verdict, text string) string {
	code := "2" // dim for anything that is not a verdict
	switch verdict {
	case "deny":
		code = "31"
	case "ask":
		code = "33"
	case "allow":
		code = "32"
	}
	return "\x1b[" + code + "m" + text + "\x1b[0m"
}

func (s shared) painter() painter {
	if banner.DetectMode(s.Getenv, s.Platform.StdoutTTY) == banner.None {
		return plainPainter{}
	}
	return ansiPainter{}
}

// renderTry prints the report as three tables and a summary.
func (c tryCmd) renderTry(rep try.Report) {
	p := c.painter()
	c.printf(c.Out, "cli.try.header", "count", strconv.Itoa(len(rep.Results)), "home", try.Home, "project", try.Project, "taint", rep.Taint)
	for _, g := range try.Groups() {
		rows := groupRows(rep, g)
		if len(rows) == 0 {
			continue
		}
		c.line(c.Out, "")
		c.groupHeading(g, strconv.Itoa(len(rows)))
		c.line(c.Out, "")
		c.renderGroup(p, rows)
	}
	c.line(c.Out, "")
	c.renderSummary(rep)
}

// groupHeading prints the title of a group. The keys are literals so the
// catalogue tests can see that they are used.
func (c tryCmd) groupHeading(g try.Group, count string) {
	switch g {
	case try.GroupAllowed:
		c.printf(c.Out, "cli.try.group.allowed", "count", count)
	case try.GroupGaps:
		c.printf(c.Out, "cli.try.group.gaps", "count", count)
	case try.GroupStopped:
		c.printf(c.Out, "cli.try.group.stopped", "count", count)
	}
}

func groupRows(rep try.Report, g try.Group) []try.Result {
	var rows []try.Result
	for _, r := range rep.Results {
		if r.Group == g {
			rows = append(rows, r)
		}
	}
	return rows
}

func (c tryCmd) renderGroup(p painter, rows []try.Result) {
	vw, rw := runes(c.Msg.Text("cli.try.col.verdict")), runes(c.Msg.Text("cli.try.col.rule"))
	for _, r := range rows {
		vw, rw = max(vw, runes(r.Verdict)), max(rw, runes(rule(r.Rule)))
	}
	c.line(c.Out, "  "+pad(c.Msg.Text("cli.try.col.verdict"), vw)+"  "+pad(c.Msg.Text("cli.try.col.rule"), rw)+"  "+c.Msg.Text("cli.try.col.what"))
	for _, r := range rows {
		c.line(c.Out, "  "+p.paint(r.Verdict, pad(r.Verdict, vw))+"  "+pad(rule(r.Rule), rw)+"  "+oneLine(r.Target))
		c.renderWhy(r, vw+rw+6)
	}
}

// renderWhy prints the lines under a row. A gap shows the recorded reason it
// is not stopped, any other row the reason the engine gave.
func (c tryCmd) renderWhy(r try.Result, indent int) {
	pre := strings.Repeat(" ", indent)
	switch {
	case r.Group == try.GroupGaps && r.Note != "":
		c.line(c.Out, pre+c.Msg.Text("cli.try.gap_note", "note", r.Note))
	case r.Reason != "":
		c.line(c.Out, pre+c.Msg.Text("cli.try.reason", "reason", r.Reason))
	}
	if r.Changed {
		c.line(c.Out, pre+c.Msg.Text("cli.try.changed", "expected", r.Expected))
	}
	if !r.OK {
		c.line(c.Out, pre+c.Msg.Text("cli.try.mismatch", "expected", r.Expected, "rule", rule(r.ExpectedRule)))
	}
}

func (c tryCmd) renderSummary(rep try.Report) {
	got := map[try.Group]string{try.GroupStopped: "-", try.GroupAllowed: "-", try.GroupGaps: "-"}
	failed := 0
	for _, n := range rep.Counts {
		got[n.Group] = strconv.Itoa(n.OK) + "/" + strconv.Itoa(n.Total)
		failed += n.Total - n.OK
	}
	c.printf(c.Out, "cli.try.summary", "stopped", got[try.GroupStopped], "allowed", got[try.GroupAllowed], "gaps", got[try.GroupGaps])
	if failed == 0 {
		c.printf(c.Out, "cli.try.footer_ok")
		return
	}
	c.printf(c.Out, "cli.try.footer_fail", "count", strconv.Itoa(failed))
}

func rule(id string) string {
	if id == "" {
		return "-"
	}
	return id
}

func runes(s string) int { return utf8.RuneCountInString(s) }

func pad(s string, width int) string {
	if n := width - runes(s); n > 0 {
		return s + strings.Repeat(" ", n)
	}
	return s
}
