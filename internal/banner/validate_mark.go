package banner

import (
	"strconv"
	"unicode/utf8"
)

func oneRune(s string) (rune, bool) {
	r, n := utf8.DecodeRuneInString(s)
	return r, n == len(s) && n > 0
}

// resolveMark resolves the mark: legend colours, characters and the pixel grid.
func (t *theme) resolveMark(m MarkConfig) error {
	chars := []struct {
		s   string
		dst *rune
	}{{m.Empty, &t.mark.empty}, {m.Chars.Full, &t.mark.full}, {m.Chars.Top, &t.mark.top}, {m.Chars.Bottom, &t.mark.bot}}
	for _, c := range chars {
		r, ok := oneRune(c.s)
		if !ok {
			return fail("mark_chars")
		}
		*c.dst = r
	}
	if err := t.legend(m); err != nil {
		return err
	}
	return t.grid(m)
}

func (t *theme) legend(m MarkConfig) error {
	pal := map[string]rgb{"hero": t.hero, "slate": t.slate, "acid": t.acid}
	t.mark.colors = map[rune]rgb{}
	for k, name := range m.Legend {
		r, ok := oneRune(k)
		col, known := pal[name]
		switch {
		case !ok:
			return fail("mark_chars")
		case !known:
			return fail("mark_colour", "name", k)
		}
		t.mark.colors[r] = col
	}
	mv, ok := oneRune(m.Moving)
	if _, defined := t.mark.colors[mv]; !ok || !defined {
		return fail("mark_moving")
	}
	t.mark.moving, t.mark.shift = mv, m.Shift
	return nil
}

func (t *theme) grid(m MarkConfig) error {
	maxRows := 2 * (t.height - 1)
	if len(m.Rows) == 0 || len(m.Rows) > maxRows {
		return fail("mark_shape", "count", strconv.Itoa(maxRows))
	}
	for _, line := range m.Rows {
		row := []rune(line)
		if len(row) == 0 || len(row) != len([]rune(m.Rows[0])) {
			return fail("mark_shape", "count", strconv.Itoa(maxRows))
		}
		for _, r := range row {
			if _, ok := t.mark.colors[r]; !ok && r != t.mark.empty {
				return fail("mark_legend", "name", string(r))
			}
		}
		t.mark.rows = append(t.mark.rows, row)
	}
	return nil
}

// sequences checks that no control sequence or environment name is empty.
func (t *theme) sequences() error {
	for _, c := range []struct{ name, v string }{
		{"reset", t.ansi.Reset},
		{"hide_cursor", t.ansi.HideCursor},
		{"show_cursor", t.ansi.ShowCursor},
		{"truecolor.prefix", t.ansi.TrueColor.Prefix},
		{"truecolor.separator", t.ansi.TrueColor.Separator},
		{"truecolor.suffix", t.ansi.TrueColor.Suffix},
		{"color256.prefix", t.ansi.Color256.Prefix},
		{"color256.suffix", t.ansi.Color256.Suffix},
		{"up.prefix", t.ansi.Up.Prefix},
		{"up.suffix", t.ansi.Up.Suffix},
	} {
		if c.v == "" {
			return fail("ansi_empty", "name", c.name)
		}
	}
	for _, c := range []struct{ name, v string }{
		{"no_color", t.env.NoColor},
		{"term", t.env.Term},
		{"colorterm", t.env.ColorTerm},
		{"dumb_term", t.env.DumbTerm},
		{"color256_marker", t.env.Color256Marker},
	} {
		if c.v == "" {
			return fail("env_empty", "name", c.name)
		}
	}
	if len(t.env.TrueColorValues) == 0 {
		return fail("env_empty", "name", "truecolor_values")
	}
	return nil
}
