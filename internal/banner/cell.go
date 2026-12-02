package banner

import "unicode/utf8"

type cell struct {
	ch  rune
	c   rgb
	set bool
}

func (t *theme) blank() cell { return cell{ch: ' '} }

func (t *theme) wordWidth() int {
	w := 0
	for _, g := range t.glyphs {
		w += len(g[0])
	}
	return w
}

func (t *theme) markCols() int { return len(t.mark.rows[0]) }

func (t *theme) wordX() int { return t.markCols() + t.gap }

// layout composes mark, wordmark and tagline on a grid. ajar is how far the
// moving leaf of the mark has slid: 0 is closed, 1 is the finished logo.
func (t *theme) layout(version string, ajar int) [][]cell {
	tag := t.tagline + "  " + version
	width := t.wordX() + max(t.wordWidth(), utf8.RuneCountInString(tag))
	grid := make([][]cell, t.height)
	for y := range grid {
		grid[y] = make([]cell, width)
		for x := range grid[y] {
			grid[y][x] = t.blank()
		}
	}
	t.placeMark(grid, ajar)
	t.placeWord(grid)
	t.placeTag(grid, tag)
	return grid
}

func (t *theme) placeWord(grid [][]cell) {
	ww := t.wordWidth()
	x := t.wordX()
	for _, g := range t.glyphs {
		for row, line := range g {
			for i, ch := range line {
				if ch == ' ' {
					continue
				}
				col := t.gradient(float64(x+i-t.wordX()) / float64(ww-1))
				if ch != t.solid {
					col = dim(col, t.outlineDim) // outline characters give the block letters depth
				}
				grid[row][x+i] = cell{ch, col, true}
			}
		}
		x += len(g[0])
	}
}

func (t *theme) placeTag(grid [][]cell, tag string) {
	own := utf8.RuneCountInString(t.tagline)
	for i, ch := range []rune(tag) {
		col := t.slate
		if i >= own {
			col = t.acid
		}
		if ch != ' ' {
			grid[t.height-1][t.wordX()+i] = cell{ch, col, true}
		}
	}
}
