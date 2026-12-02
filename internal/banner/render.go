package banner

import "strings"

// render draws the grid. Word columns right of scan are hidden and the scan
// column itself is drawn in the signal colour. A scan beyond the width draws
// the finished banner.
func (t *theme) render(grid [][]cell, m Mode, scan int) string {
	var sb strings.Builder
	for _, row := range grid {
		t.renderRow(&sb, row, m, scan)
		sb.WriteByte('\n')
	}
	return sb.String()
}

func (t *theme) renderRow(sb *strings.Builder, row []cell, m Mode, scan int) {
	var cur *rgb
	for x, c := range row {
		c = t.reveal(c, x, scan)
		if !c.set {
			if cur != nil && m != None {
				sb.WriteString(t.ansi.Reset)
				cur = nil
			}
			sb.WriteRune(c.ch)
			continue
		}
		if m != None && (cur == nil || *cur != c.c) {
			sb.WriteString(t.esc(m, c.c))
			v := c.c
			cur = &v
		}
		sb.WriteRune(c.ch)
	}
	if cur != nil {
		sb.WriteString(t.ansi.Reset)
	}
}

// reveal applies the scan line to one cell of the wordmark area.
func (t *theme) reveal(c cell, x, scan int) cell {
	if x < t.wordX() {
		return c
	}
	switch {
	case x > scan:
		return cell{ch: ' '}
	case x == scan && c.set:
		c.c = t.acid
	}
	return c
}
