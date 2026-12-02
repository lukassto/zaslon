package decode

import (
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"html"
	"regexp"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

type runner = func(text string, emit emitFunc)

// base64Offsets is how many leading characters are skipped in turn: a span can
// start inside a longer run of letters, and base64 needs the right alignment.
const base64Offsets = 4

func (d *Decoder) builders() map[string]func() (runner, error) {
	return map[string]func() (runner, error){
		"base64":    func() (runner, error) { return d.alphabetCodec("base64", decodeBase64, base64Offsets) },
		"hex":       func() (runner, error) { return d.alphabetCodec("hex", decodeHex, 1) },
		"percent":   func() (runner, error) { return d.regexCodec("percent", decodePercent, '%') },
		"html":      func() (runner, error) { return d.regexCodec("html", html.UnescapeString, '&') },
		"escape":    func() (runner, error) { return d.regexCodec("escape", decodeEscapes, '\\') },
		"reverse":   d.reverseCodec,
		"unquote":   d.unquoteCodec,
		"invisible": d.invisibleCodec,
		"utf16":     d.utf16Codec,
	}
}

// alphabetCodec finds runs of the characters of a named alphabet. With offsets
// above one it also tries the run without its first characters, because a
// span can start inside a longer run of letters and base64 needs alignment.
func (d *Decoder) alphabetCodec(name string, dec func(string) string, offsets int) (runner, error) {
	chars := d.cfg.Alphabets[name]
	if chars == "" {
		return nil, fmt.Errorf("decode data: alphabet %s is missing", name)
	}
	set, trail := newByteSet(chars), newByteSet(d.cfg.Alphabets[name+"_padding"])
	return func(text string, emit emitFunc) {
		runs(text, set, false, d.cfg.MinSpan, trail, func(start, end int) bool {
			span := text[start:end]
			for skip := 0; skip < offsets && skip < len(span); skip++ {
				if !emit(start, end, dec(span[skip:])) {
					return false
				}
			}
			return true
		})
	}, nil
}

// reverseCodec reverses every word of at least min_span bytes.
func (d *Decoder) reverseCodec() (runner, error) {
	blank := space()
	return func(text string, emit emitFunc) {
		runs(text, blank, true, d.cfg.MinSpan, byteSet{}, func(start, end int) bool {
			word := text[start:end]
			if digitCount(word) < d.cfg.Reverse.MinDigits {
				return true
			}
			return emit(start, end, reverse(word))
		})
	}, nil
}

// regexCodec finds spans with a pattern and decodes each. The pattern runs
// only when the text holds the marker byte of the form, so text that cannot
// hold it costs one byte search.
func (d *Decoder) regexCodec(name string, dec func(string) string, marker byte) (runner, error) {
	re, err := d.cfg.pattern(name)
	if err != nil {
		return nil, err
	}
	return func(text string, emit emitFunc) {
		if strings.IndexByte(text, marker) < 0 {
			return
		}
		for _, loc := range re.FindAllStringIndex(text, -1) {
			if !emit(loc[0], loc[1], dec(text[loc[0]:loc[1]])) {
				return
			}
		}
	}, nil
}

func (d *Decoder) unquoteCodec() (runner, error) {
	re, err := d.cfg.pattern("unquote")
	if err != nil {
		return nil, err
	}
	joint, err := d.cfg.pattern("joint")
	if err != nil {
		return nil, err
	}
	return func(text string, emit emitFunc) {
		if !joint.MatchString(text) {
			return
		}
		for _, loc := range re.FindAllStringIndex(text, -1) {
			val := strings.Trim(joint.ReplaceAllString(text[loc[0]:loc[1]], ""), `"'`)
			if !emit(loc[0], loc[1], val) {
				return
			}
		}
	}, nil
}

func (d *Decoder) invisibleCodec() (runner, error) {
	in, err := d.cfg.invisibleSet()
	if err != nil {
		return nil, err
	}
	var class strings.Builder
	for _, rg := range d.cfg.Invisible {
		fmt.Fprintf(&class, `\x{%X}-\x{%X}`, rg[0], rg[1])
	}
	re, err := regexp.Compile(`\S*[` + class.String() + `]\S*`)
	if err != nil {
		return nil, fmt.Errorf("decode data: invisible: %w", err)
	}
	return func(text string, emit emitFunc) {
		if !hasNonASCII(text) {
			return
		}
		for _, loc := range re.FindAllStringIndex(text, -1) {
			val := strings.Map(func(r rune) rune {
				if in(r) {
					return -1
				}
				return r
			}, text[loc[0]:loc[1]])
			if !emit(loc[0], loc[1], val) {
				return
			}
		}
	}, nil
}

// decodeBase64 accepts both alphabets, with or without padding. An undecodable
// span gives "".
func decodeBase64(s string) string {
	s = strings.NewReplacer("-", "+", "_", "/").Replace(strings.TrimRight(s, "="))
	if len(s)%4 == 1 {
		s = s[:len(s)-1]
	}
	b, err := base64.RawStdEncoding.DecodeString(s)
	if err != nil {
		return ""
	}
	return string(b)
}

func decodeHex(s string) string {
	if len(s)%2 == 1 {
		s = s[:len(s)-1]
	}
	b, err := hex.DecodeString(s)
	if err != nil {
		return ""
	}
	return string(b)
}

// decodePercent decodes every valid %XX and keeps a stray percent sign.
func decodePercent(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '%' && i+2 < len(s) && isHex(s[i+1]) && isHex(s[i+2]) {
			b.WriteByte(unhex(s[i+1])<<4 | unhex(s[i+2]))
			i += 2
			continue
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

func isHex(c byte) bool {
	return c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F'
}

func unhex(c byte) byte {
	switch {
	case c >= 'a':
		return c - 'a' + 10
	case c >= 'A':
		return c - 'A' + 10
	}
	return c - '0'
}

// escapeDigits is the number of hex digits after an escape letter, 0 for none.
func escapeDigits(c byte) int {
	switch c {
	case 'x':
		return 2
	case 'u':
		return 4
	case 'U':
		return 8
	}
	return 0
}

// decodeEscapes decodes \xNN (one byte), \uXXXX (with surrogate pairs) and
// \UXXXXXXXX. Anything else stays as it is.
func decodeEscapes(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); {
		out, n := escapeAt(s, i)
		if n == 0 {
			b.WriteByte(s[i])
			i++
			continue
		}
		b.WriteString(out)
		i += n
	}
	return b.String()
}

// escapeAt decodes the escape that starts at s[i]. It returns the decoded text
// and the number of bytes consumed, or 0 when s[i] does not start a valid one.
func escapeAt(s string, i int) (string, int) {
	if s[i] != '\\' || i+1 >= len(s) {
		return "", 0
	}
	digits := escapeDigits(s[i+1])
	v, ok := parseHex(s, i+2, digits)
	if !ok {
		return "", 0
	}
	n := 2 + digits
	switch {
	case digits == 2:
		return string([]byte{byte(v)}), n //nolint:gosec // two hex digits never exceed 0xFF
	case digits == 4 && v >= 0xD800 && v < 0xDC00:
		if lo, ok := lowSurrogate(s, i+n); ok {
			return string(utf16.DecodeRune(rune(v), rune(lo))), n + 6 //nolint:gosec // both are four hex digits
		}
		return string(utf8.RuneError), n
	}
	return string(rune(v)), n //nolint:gosec // parseHex rejects values beyond Unicode
}

func lowSurrogate(s string, at int) (int, bool) {
	if at+6 > len(s) || s[at] != '\\' || s[at+1] != 'u' {
		return 0, false
	}
	v, ok := parseHex(s, at+2, 4)
	return v, ok && v >= 0xDC00 && v < 0xE000
}

// parseHex reads digits hex digits at s[at:]. It rejects values beyond Unicode.
func parseHex(s string, at, digits int) (int, bool) {
	if digits == 0 || at+digits > len(s) {
		return 0, false
	}
	v := 0
	for _, c := range []byte(s[at : at+digits]) {
		if !isHex(c) {
			return 0, false
		}
		v = v<<4 | int(unhex(c))
	}
	return v, v <= utf8.MaxRune
}

func reverse(s string) string {
	rs := []rune(s)
	for i, j := 0, len(rs)-1; i < j; i, j = i+1, j-1 {
		rs[i], rs[j] = rs[j], rs[i]
	}
	return string(rs)
}

func digitCount(s string) int {
	n := 0
	for i := 0; i < len(s); i++ {
		if s[i] >= '0' && s[i] <= '9' {
			n++
		}
	}
	return n
}
