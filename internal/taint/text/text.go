// Package text is the small message catalogue behind the error texts of
// taint and audit. A catalogue maps stable ids to templates with {name}
// placeholders, so wording lives in data files and not in code.
package text

import (
	"bytes"
	"errors"
	"fmt"
	"strings"

	"go.yaml.in/yaml/v3"
)

// Catalog is a parsed set of templates.
type Catalog map[string]string

// Parse reads a YAML mapping of id to template. Unknown structure is an error.
func Parse(data []byte) (Catalog, error) {
	var c Catalog
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&c); err != nil {
		return nil, fmt.Errorf("message catalogue: %w", err)
	}
	return c, nil
}

// Format renders the template for id. kv are name/value pairs. An unknown id
// renders as the id itself, so a wording bug never hides an error.
func (c Catalog) Format(id string, kv ...string) string {
	t, ok := c[id]
	if !ok {
		return id
	}
	for i := 0; i+1 < len(kv); i += 2 {
		t = strings.ReplaceAll(t, "{"+kv[i]+"}", kv[i+1])
	}
	return t
}

// Errorf renders id and returns it as an error.
func (c Catalog) Errorf(id string, kv ...string) error { return errors.New(c.Format(id, kv...)) }

// Wrap renders id and joins it with cause, which stays reachable by errors.Is.
// A nil cause stays nil, so callers can wrap a call result directly.
func (c Catalog) Wrap(id string, cause error, kv ...string) error {
	if cause == nil {
		return nil
	}
	return fmt.Errorf("%s: %w", c.Format(id, kv...), cause)
}

// WrapSentinel renders id as detail behind the sentinel: "<sentinel>: <detail>".
func (c Catalog) WrapSentinel(sentinel error, id string, kv ...string) error {
	return fmt.Errorf("%w: %s", sentinel, c.Format(id, kv...))
}
