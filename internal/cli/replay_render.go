package cli

import (
	"encoding/json"
	"strconv"

	"github.com/lukassto/zaslon/internal/replay"
)

func (c replayCmd) replayJSON(rep replay.Report) int {
	b, err := json.MarshalIndent(rep, "", "  ")
	if err != nil {
		return c.fail(err)
	}
	_, _ = c.Out.Write(append(b, '\n'))
	return ExitOK
}

func pct(f float64) string { return strconv.FormatFloat(f, 'f', 1, 64) }

// renderReplay prints the report as text. Every shape in it was redacted by
// the replay package before it got here.
func (c replayCmd) renderReplay(r replay.Report) {
	c.printf(c.Out, "cli.replay.summary", "calls", itoa(r.Calls), "sessions", itoa(r.Sessions), "files", itoa(r.Files), "skipped", itoa(r.SkippedLines))
	c.printf(c.Out, "cli.replay.verdicts", "allow", itoa(r.Verdicts.Allow), "ask", itoa(r.Verdicts.Ask), "deny", itoa(r.Verdicts.Deny))
	c.rulesTable(r.Rules)
	if len(r.TopAsked) > 0 {
		c.printf(c.Out, "cli.replay.asked_head")
		c.shapeRows(r.TopAsked)
	}
	if len(r.Stopped) > 0 {
		c.printf(c.Out, "cli.replay.stopped_head")
		c.shapeRows(r.Stopped)
	}
	if r.ShapesDropped > 0 {
		c.printf(c.Out, "cli.replay.shapes_dropped", "count", itoa(r.ShapesDropped))
	}
	c.printf(c.Out, "cli.replay.ask_rate", "ask", pct(r.AskPer100), "deny", pct(r.DenyPer100), "session", pct(r.AskPerSession))
	if r.Compare != nil {
		c.renderCompare(r)
	}
}

func (c replayCmd) rulesTable(rules []replay.RuleCount) {
	if len(rules) == 0 {
		return
	}
	c.printf(c.Out, "cli.replay.rules_head")
	for _, x := range rules {
		c.printf(c.Out, "cli.replay.rule_row", "count", itoa(x.Count), "verdict", x.Verdict, "rule", x.Rule)
	}
}

func (c replayCmd) shapeRows(shapes []replay.Shape) {
	for _, s := range shapes {
		c.printf(c.Out, "cli.replay.shape_row", "count", itoa(s.Count), "shape", s.Shape, "rule", s.Rule)
	}
}

func (c replayCmd) renderCompare(r replay.Report) {
	k := r.Compare
	c.printf(c.Out, "cli.replay.compare_head", "allow", itoa(k.Verdicts.Allow), "ask", itoa(k.Verdicts.Ask), "deny", itoa(k.Verdicts.Deny), "changed", itoa(k.Changed))
	for _, t := range k.Transitions {
		c.printf(c.Out, "cli.replay.compare_transition", "count", itoa(t.Count), "from", t.From, "to", t.To)
	}
	for _, e := range k.Examples {
		c.printf(c.Out, "cli.replay.compare_example", "from", e.From, "to", e.To, "shape", e.Shape, "rule", e.ToRule)
	}
}
