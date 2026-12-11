package ctxfacts

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
)

// Limits of a predicate. They keep the text a person writes small, and the
// parser away from input that is not a predicate at all.
const (
	maxPredicateBytes = 240
	maxListValues     = 32
	maxKeyBytes       = 64
)

// Predicate is a parsed condition on a JSON document. It is false for
// everything it cannot read: a missing key, a value of another type, a time that
// is not a number. That is the closed side, a relaxation is never granted by a
// document that does not say so.
type Predicate interface {
	// Holds tests the document. now is the clock in seconds since the epoch.
	Holds(doc map[string]any, now float64) bool
}

// ParsePredicate reads one predicate. The forms are:
//
//	key                         the key is the JSON value true
//	key == value, key != value  equality of a string, number or bool
//	key in [value, value]       one of the values
//	a <= now < b                a time window, the start a and the end b are keys
//	a <= now, now < b           the half open forms
//	b - a <= N                  the span between two time keys is at most N seconds
//
// A key is a name of letters, digits, "_" and "-", and a dot reaches into a
// nested object. A value is a quoted string, a number, true, false or a bare
// word. Time keys hold seconds since the epoch, as a number or a numeric string.
// Words are separated by spaces.
func ParsePredicate(src string) (Predicate, error) {
	if len(src) > maxPredicateBytes {
		return nil, fmt.Errorf("predicate is longer than %d bytes", maxPredicateBytes)
	}
	toks, err := tokenize(src)
	if err != nil {
		return nil, err
	}
	if len(toks) == 0 {
		return nil, errors.New("predicate is empty")
	}
	for _, parse := range []func([]token) (Predicate, bool, error){parseWindow, parseSpan, parseIn, parseCompare} {
		if p, ok, err := parse(toks); ok || err != nil {
			return p, err
		}
	}
	return parseBool(toks)
}

// token is one word of a predicate. A quoted word keeps its text and is never
// an operator or a keyword.
type token struct {
	text   string
	quoted bool
}

func (t token) is(word string) bool { return !t.quoted && t.text == word }

// tokenize splits on spaces, makes "[", "]" and "," words of their own and
// reads double quoted strings with \" and \\ as the only escapes.
func tokenize(src string) ([]token, error) {
	var toks []token
	for i := 0; i < len(src); {
		switch c := src[i]; c {
		case ' ':
			i++
		case '[', ']', ',':
			toks = append(toks, token{text: string(c)})
			i++
		case '"':
			s, next, err := quoted(src, i)
			if err != nil {
				return nil, err
			}
			toks = append(toks, token{text: s, quoted: true})
			i = next
		default:
			j := i
			for j < len(src) && !strings.ContainsRune(` [],"`, rune(src[j])) {
				j++
			}
			toks = append(toks, token{text: src[i:j]})
			i = j
		}
	}
	return toks, nil
}

// quoted reads the string that starts at src[i] and returns it with the index
// after the closing quote.
func quoted(src string, i int) (string, int, error) {
	var b strings.Builder
	for j := i + 1; j < len(src); j++ {
		switch src[j] {
		case '"':
			return b.String(), j + 1, nil
		case '\\':
			j++
			if j >= len(src) || (src[j] != '"' && src[j] != '\\') {
				return "", 0, errors.New("a string knows only the escapes \\\" and \\\\")
			}
			b.WriteByte(src[j])
		default:
			b.WriteByte(src[j])
		}
	}
	return "", 0, errors.New("a string is not closed")
}

// keyPath is a name in the document, one step per dot.
type keyPath []string

func parseKey(t token) (keyPath, error) {
	if t.quoted || t.text == "" || len(t.text) > maxKeyBytes {
		return nil, fmt.Errorf("%q is not a key", t.text)
	}
	steps := strings.Split(t.text, ".")
	for _, s := range steps {
		if s == "" || strings.Trim(s, keyAlphabet) != "" {
			return nil, fmt.Errorf("%q is not a key: use letters, digits, _ and -, and a dot for a nested key", t.text)
		}
	}
	if isKeyword(t.text) {
		return nil, fmt.Errorf("%q is a keyword, not a key", t.text)
	}
	return steps, nil
}

const keyAlphabet = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789_-"

func isKeyword(s string) bool {
	switch s {
	case "now", "in", "true", "false", "==", "!=", "<=", "<", "-":
		return true
	}
	return false
}

// lookup finds the value of a key in the document.
func (k keyPath) lookup(doc map[string]any) (any, bool) {
	var cur any = doc
	for _, step := range k {
		m, ok := cur.(map[string]any)
		if !ok {
			return nil, false
		}
		if cur, ok = m[step]; !ok {
			return nil, false
		}
	}
	return cur, true
}

// seconds reads a time: a finite positive number, or a string that holds one.
func (k keyPath) seconds(doc map[string]any) (float64, bool) {
	v, ok := k.lookup(doc)
	if !ok {
		return 0, false
	}
	var f float64
	switch x := v.(type) {
	case float64:
		f = x
	case string:
		var err error
		if f, err = strconv.ParseFloat(strings.TrimSpace(x), 64); err != nil {
			return 0, false
		}
	default:
		return 0, false
	}
	if math.IsNaN(f) || math.IsInf(f, 0) || f <= 0 {
		return 0, false
	}
	return f, true
}

// parseWindow reads "a <= now < b", "a <= now" and "now < b".
func parseWindow(toks []token) (Predicate, bool, error) {
	if !hasWord(toks, "now") {
		return nil, false, nil
	}
	var w window
	rest := toks
	switch {
	case len(rest) >= 3 && rest[1].is("<=") && rest[2].is("now"):
		k, err := parseKey(rest[0])
		if err != nil {
			return nil, true, err
		}
		w.start, rest = k, rest[3:]
	case len(rest) >= 1 && rest[0].is("now"):
		rest = rest[1:]
	default:
		return nil, true, errors.New("a time window reads: a <= now < b")
	}
	if len(rest) > 0 {
		if len(rest) != 2 || !rest[0].is("<") {
			return nil, true, errors.New("a time window reads: a <= now < b")
		}
		k, err := parseKey(rest[1])
		if err != nil {
			return nil, true, err
		}
		w.end = k
	}
	if w.start == nil && w.end == nil {
		return nil, true, errors.New("a time window needs a start or an end key")
	}
	return w, true, nil
}

func hasWord(toks []token, word string) bool {
	for _, t := range toks {
		if t.is(word) {
			return true
		}
	}
	return false
}

// window holds while the clock is inside the interval. A missing end or start
// is left out of the test, never assumed.
type window struct{ start, end keyPath }

func (w window) Holds(doc map[string]any, now float64) bool {
	if math.IsNaN(now) || now <= 0 {
		return false
	}
	if w.start != nil {
		s, ok := w.start.seconds(doc)
		if !ok || s > now {
			return false
		}
	}
	if w.end != nil {
		e, ok := w.end.seconds(doc)
		if !ok || now >= e {
			return false
		}
	}
	return true
}

// parseSpan reads "b - a <= N".
func parseSpan(toks []token) (Predicate, bool, error) {
	if len(toks) < 2 || !toks[1].is("-") {
		return nil, false, nil
	}
	if len(toks) != 5 || !toks[3].is("<=") {
		return nil, true, errors.New("a span reads: b - a <= N")
	}
	end, err := parseKey(toks[0])
	if err != nil {
		return nil, true, err
	}
	start, err := parseKey(toks[2])
	if err != nil {
		return nil, true, err
	}
	n, err := strconv.ParseFloat(toks[4].text, 64)
	if err != nil || toks[4].quoted || n < 0 || math.IsNaN(n) || math.IsInf(n, 0) {
		return nil, true, fmt.Errorf("%q is not a number of seconds", toks[4].text)
	}
	return span{start: start, end: end, most: n}, true, nil
}

// span holds when the end is not before the start and the two are at most most
// seconds apart.
type span struct {
	start, end keyPath
	most       float64
}

func (s span) Holds(doc map[string]any, _ float64) bool {
	a, ok := s.start.seconds(doc)
	if !ok {
		return false
	}
	b, ok := s.end.seconds(doc)
	return ok && b >= a && b-a <= s.most
}

// literal is a value of a predicate: a string, a number or a bool.
type literal struct {
	s    string
	n    float64
	b    bool
	kind byte // 's', 'n' or 'b'
}

func parseLiteral(t token) (literal, error) {
	if t.quoted {
		return literal{kind: 's', s: t.text}, nil
	}
	switch t.text {
	case "true", "false":
		return literal{kind: 'b', b: t.text == "true"}, nil
	case "", "[", "]", ",", "==", "!=", "<=", "<", "-", "in", "now":
		return literal{}, fmt.Errorf("%q is not a value", t.text)
	}
	if n, err := strconv.ParseFloat(t.text, 64); err == nil && !math.IsNaN(n) && !math.IsInf(n, 0) {
		return literal{kind: 'n', n: n}, nil
	}
	return literal{kind: 's', s: t.text}, nil
}

// equals compares with the JSON value of the document. A value of another type
// is not equal, a string "1" does not equal the number 1.
func (l literal) equals(v any) bool {
	switch x := v.(type) {
	case string:
		return l.kind == 's' && x == l.s
	case float64:
		return l.kind == 'n' && x == l.n
	case bool:
		return l.kind == 'b' && x == l.b
	}
	return false
}

// parseIn reads "key in [a, b]".
func parseIn(toks []token) (Predicate, bool, error) {
	if len(toks) < 2 || !toks[1].is("in") {
		return nil, false, nil
	}
	k, err := parseKey(toks[0])
	if err != nil {
		return nil, true, err
	}
	rest := toks[2:]
	if len(rest) < 2 || !rest[0].is("[") || !rest[len(rest)-1].is("]") {
		return nil, true, errors.New("a list reads: key in [a, b]")
	}
	rest = rest[1 : len(rest)-1]
	var vals []literal
	for i, t := range rest {
		if i%2 == 1 {
			if !t.is(",") {
				return nil, true, errors.New("list entries are separated by commas")
			}
			continue
		}
		l, err := parseLiteral(t)
		if err != nil {
			return nil, true, err
		}
		vals = append(vals, l)
	}
	if len(rest) == 0 || len(rest)%2 == 0 {
		return nil, true, errors.New("a list needs one or more values and no comma at the end")
	}
	if len(vals) > maxListValues {
		return nil, true, fmt.Errorf("a list has at most %d values", maxListValues)
	}
	return oneOf{key: k, vals: vals}, true, nil
}

type oneOf struct {
	key  keyPath
	vals []literal
}

func (o oneOf) Holds(doc map[string]any, _ float64) bool {
	v, ok := o.key.lookup(doc)
	if !ok {
		return false
	}
	for _, l := range o.vals {
		if l.equals(v) {
			return true
		}
	}
	return false
}

// parseCompare reads "key == value" and "key != value".
func parseCompare(toks []token) (Predicate, bool, error) {
	if len(toks) < 2 || (!toks[1].is("==") && !toks[1].is("!=")) {
		return nil, false, nil
	}
	if len(toks) != 3 {
		return nil, true, errors.New("a comparison reads: key == value")
	}
	k, err := parseKey(toks[0])
	if err != nil {
		return nil, true, err
	}
	l, err := parseLiteral(toks[2])
	if err != nil {
		return nil, true, err
	}
	return compare{key: k, val: l, not: toks[1].is("!=")}, true, nil
}

// compare is equality. A missing key satisfies neither form, so "!=" never
// holds for a document that does not say anything.
type compare struct {
	key keyPath
	val literal
	not bool
}

func (c compare) Holds(doc map[string]any, _ float64) bool {
	v, ok := c.key.lookup(doc)
	if !ok {
		return false
	}
	return c.val.equals(v) != c.not
}

// parseBool reads a bare key: the JSON value true.
func parseBool(toks []token) (Predicate, error) {
	if len(toks) != 1 {
		return nil, fmt.Errorf("%q is not a predicate", joinTokens(toks))
	}
	k, err := parseKey(toks[0])
	if err != nil {
		return nil, err
	}
	return isTrue{key: k}, nil
}

func joinTokens(toks []token) string {
	parts := make([]string, len(toks))
	for i, t := range toks {
		parts[i] = t.text
	}
	return strings.Join(parts, " ")
}

type isTrue struct{ key keyPath }

func (b isTrue) Holds(doc map[string]any, _ float64) bool {
	v, ok := b.key.lookup(doc)
	t, isBool := v.(bool)
	return ok && isBool && t
}
