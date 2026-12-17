// Package messages is the one home of the wording that people read: usage
// texts, prompts, error messages, labels and warnings of the CLI and the app
// layer. The texts live in the embedded en.yml so that they can be reviewed
// and prose-linted in one place. English is the language of the hook, the CLI
// and every log: [Catalog.Text] always answers in English. The dashboard may
// ask for a translation of the few texts it shows (see locale.go), which is a
// separate, opt-in path that the hook never takes.
//
// A template contains placeholders written {name}. Parameters are data: each
// value is passed through [hook.Sanitize] before it is inserted, and the
// result is not scanned again, so a value that itself contains "{other}" is
// never expanded. Text that must reach the output byte for byte (a diff, a
// hash list) is written by the caller and does not go through a template.
//
// The messages the hook adapter formats for the agent ("zaslon: denied
// [rule-id] ...") are owned by internal/hook and are deliberately not here, so
// the format that docs/agents/denials.md documents has one source.
package messages

import (
	_ "embed" // en.yml is part of the binary.
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/lukassto/zaslon/internal/hook"
)

//go:embed en.yml
var englishYAML []byte

// maxParam bounds one inserted value in runes.
const maxParam = 300

// Messages looks up wording. Consumers depend on this interface and tests
// pass the real catalog or a fake.
type Messages interface {
	// Text renders the template for key with name/value pairs. An unknown key
	// renders as "[missing message key]" followed by the key, never as a
	// panic, so a bug in wording cannot take the guard down.
	Text(key string, kv ...string) string
}

// Catalog is the loaded set of templates.
type Catalog struct {
	templates map[string]string
	loc       localeState
}

var placeholderRe = regexp.MustCompile(`\{([a-z][a-z0-9_]*)\}`)

// Default returns the English catalog. It is compiled from en.yml into Go code
// by scripts/genbuiltin, so no YAML is parsed at start-up.
func Default() (*Catalog, error) {
	if t := generatedTemplates(); t != nil {
		return &Catalog{templates: t}, nil
	}
	return Parse(englishYAML)
}

// SourceTemplates parses en.yml. The generator reads its input through it and
// a test proves the generated catalog equals it.
func SourceTemplates() (map[string]string, error) {
	c, err := Parse(englishYAML)
	if err != nil {
		return nil, err
	}
	return c.templates, nil
}

// Parse reads a catalog. Nested YAML sections are flattened to dotted keys
// (cli.init.confirm). Every leaf must be a string and no key may repeat.
func Parse(data []byte) (*Catalog, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return nil, fmt.Errorf("message catalog: %w", err)
	}
	c := &Catalog{templates: map[string]string{}}
	if len(doc.Content) == 0 {
		return c, nil
	}
	if err := c.flatten(doc.Content[0], ""); err != nil {
		return nil, err
	}
	return c, nil
}

func (c *Catalog) flatten(n *yaml.Node, prefix string) error {
	if n.Kind != yaml.MappingNode {
		return fmt.Errorf("message catalog: %q is not a section", strings.TrimSuffix(prefix, "."))
	}
	for i := 0; i+1 < len(n.Content); i += 2 {
		key := prefix + n.Content[i].Value
		val := n.Content[i+1]
		switch {
		case val.Kind == yaml.MappingNode:
			if err := c.flatten(val, key+"."); err != nil {
				return err
			}
		case val.Kind == yaml.ScalarNode && val.ShortTag() == "!!str":
			if _, dup := c.templates[key]; dup {
				return fmt.Errorf("message catalog: duplicate key %q", key)
			}
			c.templates[key] = val.Value
		default:
			return errors.New("message catalog: " + key + " is not a string")
		}
	}
	return nil
}

// Keys returns all keys, sorted.
func (c *Catalog) Keys() []string {
	keys := make([]string, 0, len(c.templates))
	for k := range c.templates {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// Template returns the raw template of key.
func (c *Catalog) Template(key string) (string, bool) {
	t, ok := c.templates[key]
	return t, ok
}

// Placeholders returns the distinct placeholder names of a template, sorted.
// The name that selects a plural form counts as a placeholder.
func Placeholders(tmpl string) []string {
	seen := map[string]bool{}
	var out []string
	for _, re := range []*regexp.Regexp{placeholderRe, pluralHeadRe} {
		for _, m := range re.FindAllStringSubmatch(tmpl, -1) {
			if !seen[m[1]] {
				seen[m[1]] = true
				out = append(out, m[1])
			}
		}
	}
	sort.Strings(out)
	return out
}

// Text implements Messages. It answers in English, always.
func (c *Catalog) Text(key string, kv ...string) string {
	tmpl, ok := c.templates[key]
	if !ok {
		return "[missing message key] " + hook.Sanitize(key, maxParam)
	}
	return fill(tmpl, kv, "")
}

// fill inserts the parameters into a template. A plural block is resolved for
// the locale first. The English path passes no locale and never looks for one,
// so its output stays byte for byte what it was.
func fill(tmpl string, kv []string, locale string) string {
	params := make(map[string]string, len(kv)/2)
	for i := 0; i+1 < len(kv); i += 2 {
		params[kv[i]] = hook.Sanitize(kv[i+1], maxParam)
	}
	if locale != "" && strings.Contains(tmpl, "plural") {
		if t, err := expandPlurals(tmpl, locale, params); err == nil {
			tmpl = t
		}
	}
	return placeholderRe.ReplaceAllStringFunc(tmpl, func(m string) string {
		if v, ok := params[m[1:len(m)-1]]; ok {
			return v
		}
		return m
	})
}
