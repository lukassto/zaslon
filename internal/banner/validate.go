package banner

import (
	"strconv"
	"time"
	"unicode/utf8"
)

// compile validates c and resolves it into a theme.
func compile(c Config) (theme, error) {
	t := theme{tagline: c.Tagline, outlineDim: c.Colors.OutlineDim, height: c.Layout.Height, gap: c.Layout.Gap, ansi: c.Ansi, env: c.Env}
	if err := t.basics(c); err != nil {
		return theme{}, err
	}
	if err := t.palette(c.Colors); err != nil {
		return theme{}, err
	}
	if err := t.word(c.Word); err != nil {
		return theme{}, err
	}
	if err := t.resolveMark(c.Mark); err != nil {
		return theme{}, err
	}
	return t, t.sequences()
}

func (t *theme) basics(c Config) error {
	switch {
	case t.tagline == "":
		return fail("tagline_empty")
	case t.outlineDim < 0 || t.outlineDim > 1:
		return fail("dim_range")
	case c.Animation.StepWidth < 1:
		return fail("step_width")
	case c.Animation.ScanDelayMS < 0:
		return fail("delay_negative", "name", "scan_delay_ms")
	case c.Animation.SettleDelayMS < 0:
		return fail("delay_negative", "name", "settle_delay_ms")
	case t.height < 2 || t.gap < 0:
		return fail("layout_range")
	}
	t.step = c.Animation.StepWidth
	t.scanDelay = time.Duration(c.Animation.ScanDelayMS) * time.Millisecond
	t.settleDelay = time.Duration(c.Animation.SettleDelayMS) * time.Millisecond
	return nil
}

func (t *theme) palette(c ColorsConfig) error {
	named := []struct {
		name, hex string
		dst       *rgb
	}{{"hero", c.Hero, &t.hero}, {"slate", c.Slate, &t.slate}, {"acid", c.Acid, &t.acid}}
	for _, n := range named {
		col, ok := parseHex(n.hex)
		if !ok {
			return fail("color_invalid", "name", n.name, "value", n.hex)
		}
		*n.dst = col
	}
	if len(c.Gradient) != len(t.stops) {
		return fail("gradient_stops", "count", strconv.Itoa(len(c.Gradient)))
	}
	for i, h := range c.Gradient {
		col, ok := parseHex(h)
		if !ok {
			return fail("color_invalid", "name", "gradient", "value", h)
		}
		t.stops[i] = col
	}
	return nil
}

func (t *theme) word(w WordConfig) error {
	if utf8.RuneCountInString(w.Solid) != 1 {
		return fail("solid_char")
	}
	t.solid, _ = utf8.DecodeRuneInString(w.Solid)
	room := t.height - 2
	for _, g := range w.Glyphs {
		rows, err := glyphRows(g, room)
		if err != nil {
			return err
		}
		t.glyphs = append(t.glyphs, rows)
	}
	return nil
}

// glyphRows checks that all rows of a glyph have the same width and fit the layout.
func glyphRows(g GlyphConfig, room int) ([][]rune, error) {
	if len(g.Rows) == 0 || len(g.Rows) > room {
		return nil, fail("glyph_height", "name", g.Letter, "count", strconv.Itoa(len(g.Rows)), "room", strconv.Itoa(room))
	}
	rows := make([][]rune, len(g.Rows))
	for i, r := range g.Rows {
		rows[i] = []rune(r)
		if len(rows[i]) == 0 || len(rows[i]) != len(rows[0]) {
			return nil, fail("glyph_shape", "name", g.Letter, "count", strconv.Itoa(len(g.Rows)))
		}
	}
	return rows, nil
}
