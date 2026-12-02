package update

import (
	"bytes"
	_ "embed" // text.yml is part of the binary.
	"fmt"
	"strings"
	"unicode"

	"go.yaml.in/yaml/v3"
)

//go:embed text.yml
var textYAML []byte

// maxParamRunes bounds one inserted value.
const maxParamRunes = 300

// Messages renders the wording people read. The CLI may pass its own catalogue
// to share one source of wording, the embedded one is the default.
type Messages interface {
	// Text renders the template of key with name/value pairs.
	Text(key string, kv ...string) string
}

// Catalogue is a flat key to template map. A template holds {name}
// placeholders. Values are data: control characters are removed and the result
// is not scanned again, so a value that contains "{other}" is never expanded.
type Catalogue struct {
	templates map[string]string
}

// DefaultCatalogue loads the embedded English texts.
func DefaultCatalogue() (*Catalogue, error) { return ParseCatalogue(textYAML) }

// ParseCatalogue reads a flat YAML map of keys to templates.
func ParseCatalogue(data []byte) (*Catalogue, error) {
	m := map[string]string{}
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&m); err != nil {
		return nil, fmt.Errorf("update texts: %w", err)
	}
	return &Catalogue{templates: m}, nil
}

// Has reports whether key exists.
func (c *Catalogue) Has(key string) bool {
	_, ok := c.templates[key]
	return ok
}

// Keys returns all keys, in no particular order.
func (c *Catalogue) Keys() []string {
	keys := make([]string, 0, len(c.templates))
	for k := range c.templates {
		keys = append(keys, k)
	}
	return keys
}

// Template returns the raw template of key.
func (c *Catalogue) Template(key string) string { return c.templates[key] }

// Text implements Messages. An unknown key renders as a visible marker, never
// as a panic.
func (c *Catalogue) Text(key string, kv ...string) string {
	tmpl, ok := c.templates[key]
	if !ok {
		return "[missing text] " + cleanParam(key)
	}
	params := make(map[string]string, len(kv)/2)
	for i := 0; i+1 < len(kv); i += 2 {
		params[kv[i]] = cleanParam(kv[i+1])
	}
	return expand(tmpl, params)
}

// expand replaces {name} placeholders in one pass. Unknown names stay as they are.
func expand(tmpl string, params map[string]string) string {
	var b strings.Builder
	for {
		i := strings.IndexByte(tmpl, '{')
		if i < 0 {
			break
		}
		j := strings.IndexByte(tmpl[i:], '}')
		if j < 0 {
			break
		}
		name := tmpl[i+1 : i+j]
		b.WriteString(tmpl[:i])
		if v, ok := params[name]; ok {
			b.WriteString(v)
		} else {
			b.WriteString(tmpl[i : i+j+1])
		}
		tmpl = tmpl[i+j+1:]
	}
	b.WriteString(tmpl)
	return b.String()
}

// cleanParam makes a value safe to print on a terminal and bounds its size.
func cleanParam(s string) string {
	out := make([]rune, 0, len(s))
	for _, r := range s {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			r = '?'
		}
		out = append(out, r)
		if len(out) >= maxParamRunes {
			break
		}
	}
	return string(out)
}
