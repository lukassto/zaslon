package text

import (
	"errors"
	"fmt"
	"strings"

	"github.com/BurntSushi/toml"
)

// Catalog is the message catalog of the popup: flat strings plus the three
// tables for the headline texts, the program verbs and the guard's error codes.
type Catalog struct {
	strings     map[string]string
	Headlines   map[string]string
	Verbs       map[string]string
	LearnErrors map[string]string
}

type catalogFile struct {
	Headlines   map[string]string `toml:"headlines"`
	Verbs       map[string]string `toml:"verbs"`
	LearnErrors map[string]string `toml:"learn_errors"`
}

// ErrCatalog is returned for a catalog that cannot be read.
var ErrCatalog = errors.New("invalid message catalog")

// LoadCatalog reads the catalog from TOML text.
func LoadCatalog(raw []byte) (Catalog, error) {
	var flat map[string]any
	if _, err := toml.Decode(string(raw), &flat); err != nil {
		return Catalog{}, fmt.Errorf("%w: %w", ErrCatalog, err)
	}
	var tables catalogFile
	if _, err := toml.Decode(string(raw), &tables); err != nil {
		return Catalog{}, fmt.Errorf("%w: %w", ErrCatalog, err)
	}
	c := Catalog{strings: map[string]string{}, Headlines: tables.Headlines, Verbs: tables.Verbs, LearnErrors: tables.LearnErrors}
	for k, v := range flat {
		if s, ok := v.(string); ok {
			c.strings[k] = s
		}
	}
	return c, nil
}

// Has says whether a flat key exists.
func (c Catalog) Has(key string) bool {
	_, ok := c.strings[key]
	return ok
}

// Keys returns every flat key, for tests.
func (c Catalog) Keys() []string {
	out := make([]string, 0, len(c.strings))
	for k := range c.strings {
		out = append(out, k)
	}
	return out
}

// T returns the string of a key with {name} placeholders filled from the
// name/value pairs. A missing key returns the key itself, so a gap in the
// catalog shows up on screen and in the tests instead of as an empty string.
func (c Catalog) T(key string, kv ...string) string {
	tmpl, ok := c.strings[key]
	if !ok {
		return key
	}
	return Format(tmpl, kv...)
}

// Format fills {name} placeholders from name/value pairs in one pass, so a
// value that contains braces is never expanded again. An unknown name stays.
func Format(tmpl string, kv ...string) string {
	vals := make(map[string]string, len(kv)/2)
	for i := 0; i+1 < len(kv); i += 2 {
		vals[kv[i]] = kv[i+1]
	}
	var b strings.Builder
	for i := 0; i < len(tmpl); {
		if tmpl[i] == '{' {
			if end := strings.IndexByte(tmpl[i:], '}'); end > 0 {
				if v, ok := vals[tmpl[i+1:i+end]]; ok {
					b.WriteString(v)
					i += end + 1
					continue
				}
			}
		}
		b.WriteByte(tmpl[i])
		i++
	}
	return b.String()
}
