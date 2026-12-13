package toolclass

import (
	"bytes"
	_ "embed" // The classes are part of the binary, so they can never be missing.
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
)

//go:embed data/toolclass.yaml
var configYAML []byte

// RuleUnknownTool is the rule id of the ask for a tool that tools.yml does not list.
const RuleUnknownTool = "zaslon.unknown-tool"

// Class names. Their definitions are in the configuration, these are the
// names the code itself refers to.
const (
	ClassNone = "none"
	// ShapeOther is the class word of a call whose input fits no class. It is
	// never classifiable, but it shows that a tool varies.
	ShapeOther = "other"
)

// Class is the definition of one class.
type Class struct {
	StandIn string   `yaml:"stand_in"`
	Fields  []string `yaml:"fields"`
	Target  string   `yaml:"target"`
}

// Config holds the classes and the limits of the file.
type Config struct {
	FileName        string           `yaml:"file_name"`
	MaxEntries      int              `yaml:"max_entries"`
	Classes         map[string]Class `yaml:"classes"`
	DescribingField []string         `yaml:"describing_fields"`
}

// DefaultConfig returns the embedded, validated configuration.
func DefaultConfig() (Config, error) { return ParseConfig(configYAML) }

// ParseConfig decodes YAML with unknown keys rejected and validates the result.
func ParseConfig(data []byte) (Config, error) {
	var c Config
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&c); err != nil && !errors.Is(err, io.EOF) {
		return Config{}, fmt.Errorf("toolclass config: %w", err)
	}
	return c, c.Validate()
}

// Validate checks every value.
func (c Config) Validate() error {
	if c.FileName == "" || strings.ContainsAny(c.FileName, `/\`) || c.MaxEntries < 1 {
		return errors.New("toolclass config: file_name must be a plain name and max_entries positive")
	}
	if _, ok := c.Classes[ClassNone]; !ok {
		return errors.New("toolclass config: the class none is required")
	}
	seen := map[string]bool{}
	for name, cl := range c.Classes {
		if err := cl.validate(name, seen); err != nil {
			return err
		}
	}
	return nil
}

// validate checks one class. seen holds the fields of the classes before it,
// because a field names the target of one class only.
func (cl Class) validate(name string, seen map[string]bool) error {
	if name == ShapeOther || strings.ContainsAny(name, " \t") || name == "" || cl.StandIn == "" {
		return fmt.Errorf("toolclass config: class %q needs a plain name and a stand_in", name)
	}
	if (len(cl.Fields) == 0) != (cl.Target == "") {
		return fmt.Errorf("toolclass config: class %q needs fields and a target, or neither", name)
	}
	for _, f := range cl.Fields {
		if f == "" || seen[f] {
			return fmt.Errorf("toolclass config: field %q is empty or in two classes", f)
		}
		seen[f] = true
	}
	return nil
}

// Names returns the class names, sorted.
func (c Config) Names() []string {
	names := make([]string, 0, len(c.Classes))
	for n := range c.Classes {
		names = append(names, n)
	}
	slices.Sort(names)
	return names
}
