package banner

import (
	"slices"
	"strings"
)

// Mode is the colour capability of the output.
type Mode int

// Colour modes, from none to 24 bit.
const (
	None Mode = iota
	ANSI256
	TrueColor
)

// DetectMode picks the richest colour mode the terminal announces.
// Anything that is not an interactive terminal gets no colour.
func (b *Banner) DetectMode(getenv func(string) string, tty bool) Mode {
	e := b.th.env
	if !tty || getenv(e.NoColor) != "" || getenv(e.Term) == e.DumbTerm {
		return None
	}
	if slices.Contains(e.TrueColorValues, getenv(e.ColorTerm)) {
		return TrueColor
	}
	if strings.Contains(getenv(e.Term), e.Color256Marker) {
		return ANSI256
	}
	return None
}
