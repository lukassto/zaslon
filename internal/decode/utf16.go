package decode

import (
	"strings"
	"unicode/utf16"
)

// Byte order marks as they appear in a Go string that holds raw bytes.
const (
	bomLE = "\xff\xfe"
	bomBE = "\xfe\xff"
)

// utf16Codec finds UTF-16 text in a string of raw bytes: a run of printable
// ASCII units in either byte order, or any printable units after a byte order
// mark. It scans by hand because the bytes are not valid UTF-8, which the
// regular expression engine would read as replacement characters.
func (d *Decoder) utf16Codec() (runner, error) {
	minBytes := 2 * d.cfg.UTF16.MinChars
	return func(text string, emit emitFunc) {
		if strings.IndexByte(text, 0) < 0 && !strings.Contains(text, bomLE) && !strings.Contains(text, bomBE) {
			return
		}
		readings := []reading{{le: true, bom: bomLE}, {bom: bomBE}}
		for i := 0; i+1 < len(text); i++ {
			for r := range readings {
				if !readings[r].step(text, i, minBytes/2, emit) {
					return
				}
			}
		}
	}, nil
}

// reading is one way to read the bytes: a byte order with its mark. Both byte
// orders can fit the same bytes shifted by one, so each keeps its own cursor
// and sees the whole run.
type reading struct {
	le   bool
	bom  string
	next int // first byte not yet covered by an emitted run
}

// step looks for a run at i and emits it. It returns false when emit stopped.
func (r *reading) step(text string, i, minUnits int, emit emitFunc) bool {
	if i < r.next {
		return true
	}
	end, val := wideAt(text, i, r.le, r.bom, minUnits)
	if end == i {
		return true
	}
	r.next = end
	return emit(i, end, val)
}

// wideAt decodes the run of one byte order that starts at i: after a byte
// order mark any printable unit, otherwise printable ASCII units only.
func wideAt(text string, i int, le bool, bom string, minUnits int) (int, string) {
	if strings.HasPrefix(text[i:], bom) {
		return wideRun(text, i, len(bom), le, false, 1)
	}
	return wideRun(text, i, 0, le, true, minUnits)
}

// wideRun reads units from text[i+skip:] while they are printable (ASCII only
// when asciiOnly is set) and returns the end of the run, or i when it has fewer
// than minUnits units.
func wideRun(text string, i, skip int, le, asciiOnly bool, minUnits int) (int, string) {
	var units []uint16
	j := i + skip
	for ; j+1 < len(text); j += 2 {
		lo, hi := text[j], text[j+1]
		if !le {
			lo, hi = hi, lo
		}
		u := uint16(hi)<<8 | uint16(lo)
		if !printableUnit(u, asciiOnly) {
			break
		}
		units = append(units, u)
	}
	if len(units) < minUnits {
		return i, ""
	}
	return j, string(utf16.Decode(units))
}

func printableUnit(u uint16, asciiOnly bool) bool {
	switch {
	case u == '\n' || u == '\t' || u == '\r':
		return true
	case u < 0x20 || u == 0x7f:
		return false
	case asciiOnly:
		return u < 0x7f
	}
	return u < 0xFFFE && (u < 0x80 || u > 0x9f)
}
