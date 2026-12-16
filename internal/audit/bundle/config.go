package bundle

import (
	"bytes"
	_ "embed" // bundle.yaml is part of the binary, so the limits can never be missing.
	"errors"
	"fmt"
	"io"

	"go.yaml.in/yaml/v3"
)

//go:embed data/bundle.yaml
var bundleYAML []byte

// Config is the typed form of data/bundle.yaml.
type Config struct {
	Format string `yaml:"format"`
	Limits struct {
		MaxBytes   int `yaml:"max_bytes"`
		MaxRecords int `yaml:"max_records"`
	} `yaml:"limits"`
	FilterValueMax int `yaml:"filter_value_max"`
}

// DefaultConfig returns the embedded, validated configuration.
func DefaultConfig() (Config, error) { return ParseConfig(bundleYAML) }

// ParseConfig decodes YAML with unknown keys rejected and validates the result.
func ParseConfig(data []byte) (Config, error) {
	var c Config
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&c); err != nil && !errors.Is(err, io.EOF) {
		return Config{}, fmt.Errorf("bundle config: %w", err)
	}
	if c.Format == "" || c.Limits.MaxBytes < 1 || c.Limits.MaxRecords < 1 || c.FilterValueMax < 1 {
		return Config{}, errors.New("bundle config: a name or limit is missing")
	}
	return c, nil
}
