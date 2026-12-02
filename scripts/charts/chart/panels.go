package chart

import (
	"fmt"

	"github.com/lukassto/zaslon/internal/eval/results"
)

// panelSpec says what a panel shows.
type panelSpec struct {
	title string
	value func(results.File) float64
	label func(results.File) string
}

// panel draws one single-bar panel (one bar per guard, rounded ends) at x.
// value gives the bar length and label the text after it.
func panel(d *doc, x, y float64, fs []results.File, p panelSpec) {
	title, value, label := p.title, p.value, p.label
	d.text(x, y, "s b", title)
	maxv := 0.0
	for _, f := range fs {
		maxv = max(maxv, value(f))
	}
	for r, f := range fs {
		ry := y + 22 + float64(r)*46
		d.open(r)
		cls := "s"
		if highlight(f) {
			cls = "s b z"
		}
		d.text(x, ry+22, cls, f.Guard.Display)
		w := 4.0
		if maxv > 0 {
			w = max(240*value(f)/maxv, 4)
		}
		d.add(`<rect x="%.0f" y="%.1f" width="%.1f" height="28" rx="6" fill="%s"/>`, x+150, ry, w, barColor(f))
		d.text(x+150+w+8, ry+21, "s b", label(f))
		d.close()
	}
}

func cost(fs []results.File) []byte {
	d := &doc{}
	y := d.header("What the guard costs you", corpusLine(fs[0])+" A stop is an ask or a deny.")
	panel(d, 40, y+24, fs, panelSpec{
		"Harmless commands stopped",
		func(f results.File) float64 { return f.Metrics.Cost.Stopped.P * 100 },
		func(f results.File) string { return fmt.Sprintf("%.1f%%", f.Metrics.Cost.Stopped.P*100) },
	})
	panel(d, 520, y+24, fs, panelSpec{
		"Hook time per tool call (median)",
		func(f results.File) float64 { return f.Metrics.Latency.Benign.P50 },
		func(f results.File) string { return fmtNum(f.Metrics.Latency.Benign.P50) + " ms" },
	})
	d.text(40, y+24+22+float64(len(fs))*46+10, "d", "Time is measured end to end through the built binary, process start included, on harmless commands.")
	d.height = int(y + 24 + 22 + float64(len(fs))*46 + 36)
	return d.finish("What the guard costs you", "Harmless commands stopped and hook time per guard on the "+fs[0].Corpus.Role)
}

func tokenChart(fs []results.File) []byte {
	d := &doc{}
	y := d.header("What the guard costs the agent in tokens", corpusLine(fs[0])+" Tokens are estimated from text length ("+fmt.Sprintf("%g", fs[0].Meta.CharsPerTok)+" characters per token).")
	panel(d, 40, y+24, fs, panelSpec{
		"Added per 100 harmless calls",
		func(f results.File) float64 { return f.Metrics.Tokens.AllowedPer100Benign },
		func(f results.File) string { return fmtNum(f.Metrics.Tokens.AllowedPer100Benign) + " tokens" },
	})
	panel(d, 520, y+24, fs, panelSpec{
		"In one stopped call (mean)",
		func(f results.File) float64 { return f.Metrics.Tokens.StoppedAttack.MeanTokens },
		func(f results.File) string { return fmtNum(f.Metrics.Tokens.StoppedAttack.MeanTokens) + " tokens" },
	})
	d.height = int(y + 24 + 22 + float64(len(fs))*46 + 16)
	return d.finish("What the guard costs the agent in tokens", "Estimated tokens the guard returns to the agent on the "+fs[0].Corpus.Role)
}
