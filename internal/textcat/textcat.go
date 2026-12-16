// Package textcat is a small catalogue of human text for packages that must
// not depend on the application wide message catalogue (internal/messages sits
// above them). A package embeds its own YAML file of ids and templates,
// parses it once and renders text by id.
//
// A template contains placeholders written {name}. Parameters are data: each
// value goes through the cleaning function before it is inserted, and the
// result is never scanned again, so a value that itself contains "{other}" is
// not expanded.
package textcat

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"go.yaml.in/yaml/v3"
)

// MissingPrefix starts the text rendered for an unknown id. A wording bug must
// never take a guard down, so Text does not panic.
const MissingPrefix = "[missing text] "

var placeholderRe = regexp.MustCompile(`\{([a-z][a-z0-9_]*)\}`)

// Catalog is a parsed set of templates.
type Catalog struct {
	templates map[string]string
	clean     func(string) string
	marked    bool
}

// Parse reads a flat YAML mapping of ids to template strings. clean is applied
// to every parameter value, nil selects [Printable].
func Parse(data []byte, clean func(string) string) (*Catalog, error) {
	var templates map[string]string
	dec := yaml.NewDecoder(strings.NewReader(string(data)))
	dec.KnownFields(true)
	if err := dec.Decode(&templates); err != nil {
		return nil, fmt.Errorf("text catalogue: %w", err)
	}
	if len(templates) == 0 {
		return nil, errors.New("text catalogue: no entries")
	}
	if clean == nil {
		clean = Printable
	}
	return &Catalog{templates: templates, clean: clean}, nil
}

// MustParse is Parse for embedded data that a unit test has proven valid.
func MustParse(data []byte, clean func(string) string) *Catalog {
	c, err := Parse(data, clean)
	if err != nil {
		panic(err)
	}
	return c
}

// Printable replaces characters that are not printable with a question mark
// and collapses nothing else.
func Printable(s string) string {
	return strings.Map(func(r rune) rune {
		if !unicode.IsPrint(r) {
			return '?'
		}
		return r
	}, s)
}

// Text renders the template of id with name/value pairs.
func (c *Catalog) Text(id string, kv ...string) string {
	tmpl, ok := c.templates[id]
	if !ok {
		return MissingPrefix + Printable(id)
	}
	if c.marked {
		return c.mark(id, kv)
	}
	params := make(map[string]string, len(kv)/2)
	for i := 0; i+1 < len(kv); i += 2 {
		params[kv[i]] = c.clean(kv[i+1])
	}
	return placeholderRe.ReplaceAllStringFunc(tmpl, func(m string) string {
		if v, ok := params[m[1:len(m)-1]]; ok {
			return v
		}
		return m
	})
}

// Errorf renders the template of id and wraps cause when it is not nil, in the
// form "text: cause".
func (c *Catalog) Errorf(id string, cause error, kv ...string) error {
	text := c.Text(id, kv...)
	if cause == nil {
		return errors.New(text)
	}
	return fmt.Errorf("%s: %w", text, cause)
}

// Keys returns all ids, sorted.
func (c *Catalog) Keys() []string {
	keys := make([]string, 0, len(c.templates))
	for k := range c.templates {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}

// Has reports whether id exists.
func (c *Catalog) Has(id string) bool {
	_, ok := c.templates[id]
	return ok
}

// Placeholders returns the distinct placeholder names of an id, sorted.
func (c *Catalog) Placeholders(id string) []string {
	var out []string
	for _, m := range placeholderRe.FindAllStringSubmatch(c.templates[id], -1) {
		if !slices.Contains(out, m[1]) {
			out = append(out, m[1])
		}
	}
	slices.Sort(out)
	return out
}

// Marked returns a copy that renders every text as a mark of its id and its
// parameters instead of a sentence, see [Catalog.Decode]. The receiver is not
// changed.
func (c *Catalog) Marked() *Catalog {
	out := *c
	out.marked = true
	return &out
}

// The marks are control characters, so no sentence of a catalogue contains
// them. A parameter value keeps them on purpose: it may be the mark of another
// text that was built first and is nested in this one.
const (
	markOpen  = '\x02'
	markClose = '\x03'
	markSep   = '\x1f'
	markEq    = '\x1d'
)

func isMark(r rune) bool {
	return r == markOpen || r == markClose || r == markSep || r == markEq
}

// keepMarks is the cleaning of a value in a mark: like the usual cleaning, but
// the marks of a nested text survive. A value from a file that carries marks
// of its own can at most pick another text of the catalogue, and Decode
// accepts only ids that the catalogue has.
func keepMarks(v string, clean func(string) string) string {
	var b strings.Builder
	for _, r := range v {
		if isMark(r) {
			b.WriteRune(r)
			continue
		}
		b.WriteString(clean(string(r)))
	}
	return b.String()
}

func (c *Catalog) mark(id string, kv []string) string { return mark(id, kv, c.clean) }

// Mark renders a text as a mark of its id and parameters for a caller that has
// no catalogue of its own, such as a wrapper around another message source.
// Values are cleaned with [Printable], the marks of nested texts survive.
func Mark(id string, kv ...string) string { return mark(id, kv, Printable) }

func mark(id string, kv []string, clean func(string) string) string {
	var b strings.Builder
	b.WriteRune(markOpen)
	b.WriteString(id)
	for i := 0; i+1 < len(kv); i += 2 {
		b.WriteRune(markSep)
		b.WriteString(kv[i])
		b.WriteRune(markEq)
		b.WriteString(keepMarks(kv[i+1], clean))
	}
	b.WriteRune(markClose)
	return b.String()
}

// Decode turns text that a marked catalogue rendered into sentences. Every
// mark is worded with the template that other returns for its id, or with the
// template of this catalogue when other has none, and the nested marks of its
// values are worded first. Text outside any mark stays as it is, and so does a
// mark that is cut off or names an id this catalogue does not have: Decode
// never fails on input from a file.
func (c *Catalog) Decode(text string, other func(id string) (string, bool)) string {
	return Decode(text, func(id string) (string, bool) {
		english, ok := c.templates[id]
		if !ok {
			return "", false
		}
		if other != nil {
			if t, found := other(id); found {
				return t, true
			}
		}
		return english, true
	})
}

// Template returns the template of id.
func (c *Catalog) Template(id string) (string, bool) {
	t, ok := c.templates[id]
	return t, ok
}

// Decode words text that was rendered as marks. lookup returns the template
// of an id, or false for an id nobody knows, which then shows as missing text.
// Text outside any mark stays as it is, and a mark that is cut off is dropped:
// Decode never fails on input that came from a file.
func Decode(text string, lookup func(id string) (string, bool)) string {
	var b strings.Builder
	for i := 0; i < len(text); {
		r, w := utf8.DecodeRuneInString(text[i:])
		switch r {
		case markOpen:
			body, next, ok := splitMark(text, i+w)
			if !ok {
				i += w // a mark that is never closed is dropped
				continue
			}
			b.WriteString(word(body, lookup))
			i = next
		case markClose, markSep, markEq:
			i += w
		default:
			b.WriteRune(r)
			i += w
		}
	}
	return b.String()
}

// splitMark returns the text between the open mark before i and its matching
// close mark, and the index after that close mark.
func splitMark(text string, i int) (body string, next int, ok bool) {
	depth := 1
	for j := i; j < len(text); {
		r, w := utf8.DecodeRuneInString(text[j:])
		switch r {
		case markOpen:
			depth++
		case markClose:
			depth--
			if depth == 0 {
				return text[i:j], j + w, true
			}
		}
		j += w
	}
	return "", len(text), false
}

// word renders the body of one mark: the id, then the parameters.
func word(body string, lookup func(string) (string, bool)) string {
	parts := splitTop(body)
	id := parts[0]
	tmpl, ok := lookup(id)
	if !ok {
		return MissingPrefix + Printable(id)
	}
	params := map[string]string{}
	for _, p := range parts[1:] {
		name, value, found := strings.Cut(p, string(markEq))
		if found {
			params[name] = Decode(value, lookup)
		}
	}
	return placeholderRe.ReplaceAllStringFunc(tmpl, func(m string) string {
		if v, ok := params[m[1:len(m)-1]]; ok {
			return v
		}
		return m
	})
}

// splitTop splits a mark body at the separators that are not inside a nested mark.
func splitTop(body string) []string {
	var parts []string
	depth, start := 0, 0
	for j, r := range body {
		switch r {
		case markOpen:
			depth++
		case markClose:
			depth--
		case markSep:
			if depth == 0 {
				parts = append(parts, body[start:j])
				start = j + 1
			}
		}
	}
	return append(parts, body[start:])
}
