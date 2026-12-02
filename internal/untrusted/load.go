package untrusted

import (
	"bytes"
	_ "embed" // patterns.yaml is part of the binary, so the scanner can never lack its rules.
	"errors"
	"io"

	"go.yaml.in/yaml/v3"
)

//go:embed data/patterns.yaml
var patternsYAML []byte

// DefaultConfig returns the embedded, validated pattern data.
func DefaultConfig() (Config, error) { return ParseConfig(patternsYAML) }

// ParseConfig decodes YAML with unknown keys rejected and validates the result.
func ParseConfig(data []byte) (Config, error) {
	c, err := parseConfig(data)
	if err != nil {
		return Config{}, err
	}
	if _, err := New(c); err != nil {
		return Config{}, err
	}
	return c, nil
}

// Default builds a Scanner from the embedded data: one decode, one compile.
func Default() (*Scanner, error) {
	c, err := parseConfig(patternsYAML)
	if err != nil {
		return nil, err
	}
	return New(c)
}

func parseConfig(data []byte) (Config, error) {
	var c Config
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&c); err != nil && !errors.Is(err, io.EOF) {
		return Config{}, fail("syntax", "detail", err.Error())
	}
	return c, nil
}
