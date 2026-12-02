// Package chart renders the evaluation result files as SVG charts in the
// brand style. It only ever draws numbers from real result files: Render
// fails when there is nothing to draw.
//
// Every chart is complete without animation. The optional SMIL only hides a
// row at time zero with a <set> and lets it appear in turn, so a renderer
// that ignores SMIL shows the finished chart.
package chart

import (
	"fmt"
	"html"
	"strings"
)

// Palette, see docs/brand.md.
const (
	colVoid   = "#0D1117"
	colOrchid = "#B923FF"
	colSlate  = "#868DA6"
	colAcid   = "#CCFF00"
	colMissed = "#FF7B72"
	colInk    = "#14181F"
)

const width = 1000

const styleBlock = `<style>text{font-family:ui-sans-serif,system-ui,-apple-system,"Segoe UI",sans-serif;fill:#E6E9EF}.d{fill:#9AA1B5}.s{font-size:15px}.h{font-size:20px;font-weight:700}.b{font-weight:700}.z{fill:#C65BFF}.ink{fill:` + colInk + `}</style>`

// doc builds one SVG document.
type doc struct {
	b      strings.Builder
	defs   []string
	height int
}

func (d *doc) add(format string, a ...any) { fmt.Fprintf(&d.b, format+"\n", a...) }

func esc(s string) string { return html.EscapeString(s) }

// text writes a text element. class may be empty.
func (d *doc) text(x, y float64, class, s string) {
	d.add(`<text x="%.1f" y="%.1f" class="%s">%s</text>`, x, y, class, esc(s))
}

// open starts a reveal group for row i: visible in the markup, hidden at
// time zero by a <set> that ends when the row's turn comes.
func (d *doc) open(i int) {
	d.add(`<g><set attributeName="opacity" to="0" begin="0s" end="%.2fs"/>`, 0.2+0.2*float64(i))
}

func (d *doc) close() { d.add("</g>") }

func (d *doc) finish(title, label string) []byte {
	head := fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %d %d" width="%d" height="%d" role="img" aria-label="%s">`+"\n<title>%s</title>\n%s\n",
		width, d.height, width, d.height, esc(label), esc(title), styleBlock)
	var defs string
	if len(d.defs) > 0 {
		defs = "<defs>" + strings.Join(d.defs, "") + "</defs>\n"
	}
	bg := fmt.Sprintf(`<rect width="%d" height="%d" rx="18" fill="%s"/>`+"\n", width, d.height, colVoid)
	return []byte(head + defs + bg + d.b.String() + "</svg>\n")
}

// wrap breaks s into lines of at most n characters.
func wrap(s string, n int) []string {
	var lines []string
	cur := ""
	for _, w := range strings.Fields(s) {
		if cur != "" && len(cur)+1+len(w) > n {
			lines = append(lines, cur)
			cur = w
			continue
		}
		cur = strings.TrimSpace(cur + " " + w)
	}
	if cur != "" {
		lines = append(lines, cur)
	}
	return lines
}

// header writes the title and the wrapped subtitle and returns the y below.
func (d *doc) header(title, sub string) float64 {
	d.text(40, 52, "h", title)
	y := 78.0
	for _, l := range wrap(sub, 100) {
		d.text(40, y, "s d", l)
		y += 21
	}
	return y + 14
}

// fmtNum formats a measured number with a sensible number of digits.
func fmtNum(v float64) string {
	switch {
	case v == 0:
		return "0"
	case v < 1:
		return fmt.Sprintf("%.2f", v)
	case v < 10:
		return fmt.Sprintf("%.1f", v)
	}
	return fmt.Sprintf("%.0f", v)
}
