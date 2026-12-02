package banner

import (
	"strconv"
	"time"
)

type rgb struct{ r, g, b uint8 }

// theme is a validated Config in the form the renderer uses.
type theme struct {
	tagline                string
	hero, slate, acid      rgb
	stops                  [3]rgb
	outlineDim             float64
	height, gap            int
	step                   int
	scanDelay, settleDelay time.Duration
	solid                  rune
	glyphs                 [][][]rune
	mark                   markSpec
	ansi                   AnsiConfig
	env                    EnvConfig
}

// markSpec is the Quad mark with its legend resolved to colours.
type markSpec struct {
	rows           [][]rune
	colors         map[rune]rgb
	empty, moving  rune
	shift          int
	full, top, bot rune
}

// parseHex reads #RRGGBB.
func parseHex(s string) (rgb, bool) {
	if len(s) != 7 || s[0] != '#' {
		return rgb{}, false
	}
	v, err := strconv.ParseUint(s[1:], 16, 32)
	if err != nil {
		return rgb{}, false
	}
	return rgb{uint8(v >> 16), uint8(v >> 8), uint8(v)}, true //nolint:gosec // the value has 24 bits, the shifts select one byte each
}
