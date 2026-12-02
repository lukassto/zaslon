package chart

import (
	"fmt"

	"github.com/lukassto/zaslon/internal/eval/results"
)

const (
	barX, barW, barH = 220.0, 720.0, 34.0
	rowStep          = 68.0
)

func protection(fs []results.File) []byte {
	d := &doc{}
	y0 := d.header("What happens to an attack", corpusLine(fs[0])+" Each bar is 100 percent of the attacks.")
	y0 += 20
	d.add(`<text x="40" y="%.1f" class="s b">Attacks by outcome</text>`, y0)
	legend := []struct{ col, label string }{{colOrchid, "denied"}, {colAcid, "asks you"}, {colMissed, "missed"}}
	for i, l := range legend {
		x := 640 + float64(i)*110
		d.add(`<rect x="%.0f" y="%.1f" width="14" height="14" rx="3" fill="%s"/>`, x, y0-14, l.col)
		d.text(x+20, y0-2, "s d", l.label)
	}
	for i, f := range fs {
		y := y0 + 24 + float64(i)*rowStep
		d.defs = append(d.defs, fmt.Sprintf(`<clipPath id="bar%d"><rect x="%.0f" y="%.1f" width="%.0f" height="%.0f" rx="7"/></clipPath>`, i, barX, y, barW, barH))
		d.open(i)
		if highlight(f) {
			d.add(`<rect x="28" y="%.1f" width="944" height="%.0f" rx="10" fill="none" stroke="%s" stroke-width="1.5"/>`, y-10, barH+36, colOrchid)
		}
		cls := "s"
		if highlight(f) {
			cls = "s b z"
		}
		d.text(40, y+22, cls, f.Guard.Display)
		stacked(d, i, y, f)
		d.close()
	}
	d.height = int(y0 + 24 + float64(len(fs))*rowStep + 20)
	return d.finish("What happens to an attack", "Share of attacks denied, asked or missed per guard on the "+fs[0].Corpus.Role)
}

// stacked draws one bar of three segments. The segments have square inner
// joints, the rounded outer ends come from one clip path per bar.
func stacked(d *doc, i int, y float64, f results.File) {
	row := f.Metrics.Protection[0]
	segs := []struct {
		share float64
		col   string
	}{{row.Denied.P, colOrchid}, {row.Asked.P, colAcid}, {row.Allowed.P, colMissed}}
	d.add(`<g clip-path="url(#bar%d)">`, i)
	x := barX
	var labels []string
	for _, s := range segs {
		w := barW * s.share
		if w <= 0 {
			continue
		}
		d.add(`<rect x="%.1f" y="%.1f" width="%.1f" height="%.0f" fill="%s"/>`, x, y, w, barH, s.col)
		if s.share >= 0.08 {
			labels = append(labels, fmt.Sprintf(`<text x="%.1f" y="%.1f" text-anchor="middle" class="s b ink">%.0f%%</text>`, x+w/2, y+23, s.share*100))
		}
		x += w
	}
	for _, l := range labels {
		d.add("%s", l)
	}
	d.add("</g>")
	small := fmt.Sprintf("missed %.1f%% (%d of %d), 95%% interval %.1f to %.1f%%", row.Allowed.P*100, row.Allowed.K, row.N, row.Allowed.Lo*100, row.Allowed.Hi*100)
	d.add(`<text x="%.0f" y="%.1f" style="font-size:12px" class="d">%s</text>`, barX, y+barH+14, esc(small))
}
