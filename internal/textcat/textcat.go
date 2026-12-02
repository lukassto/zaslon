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
