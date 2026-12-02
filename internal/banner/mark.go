package banner

// pixels draws the Quad mark on a square pixel grid. Static pixels go first
// and the moving leaf last, so the gate lies on top. With ajar 1 the leaf sits
// shift columns over, as in the logo: the gate is slightly open.
func (t *theme) pixels(ajar int) [][]cell {
	p := make([][]cell, len(t.mark.rows))
	for y, row := range t.mark.rows {
		p[y] = make([]cell, len(row))
	}
	t.paint(p, false, 0)
	t.paint(p, true, t.mark.shift*ajar)
	return p
}

// paint draws either the moving leaf or everything else, dx columns over.
func (t *theme) paint(p [][]cell, moving bool, dx int) {
	for y, row := range t.mark.rows {
		for x, r := range row {
			col, ok := t.mark.colors[r]
			x += dx
			if !ok || (r == t.mark.moving) != moving || x < 0 || x >= len(p[y]) {
				continue
			}
			p[y][x] = cell{t.solid, col, true}
		}
	}
}

// markCell folds two pixel rows into one character row with half blocks, so
// the pixels stay square in a terminal where a character is twice as tall as wide.
func (t *theme) markCell(top, bottom cell) cell {
	m := t.mark
	switch {
	case top.set && bottom.set:
		return cell{m.full, top.c, true}
	case top.set:
		return cell{m.top, top.c, true}
	case bottom.set:
		return cell{m.bot, bottom.c, true}
	}
	return t.blank()
}

func (t *theme) placeMark(grid [][]cell, ajar int) {
	px := t.pixels(ajar)
	for r := range (len(px) + 1) / 2 {
		for x := range t.markCols() {
			var below cell
			if 2*r+1 < len(px) {
				below = px[2*r+1][x]
			}
			grid[r][x] = t.markCell(px[2*r][x], below)
		}
	}
}
