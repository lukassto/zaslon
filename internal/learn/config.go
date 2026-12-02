package learn

import (
	"bytes"
	_ "embed" // The thresholds are part of the binary, so they can never be missing.
	"errors"
	"fmt"
	"io"

	"go.yaml.in/yaml/v3"
)

//go:embed data/learn.yaml
var configYAML []byte

// Threshold is a minimum of evidence.
type Threshold struct {
	MinCount        int `yaml:"min_count"`
	MinDistinctDays int `yaml:"min_distinct_days"`
}

// Config holds the thresholds.
type Config struct {
	Threshold      `yaml:",inline"`
	WindowDays     int       `yaml:"window_days"`
	MaxSuggestions int       `yaml:"max_suggestions"`
	IDLength       int       `yaml:"id_length"`
	Improve        Threshold `yaml:"improve"`
}

// DefaultConfig returns the embedded, validated configuration.
func DefaultConfig() (Config, error) { return ParseConfig(configYAML) }

// ParseConfig decodes YAML with unknown keys rejected and validates the result.
func ParseConfig(data []byte) (Config, error) {
	var c Config
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&c); err != nil && !errors.Is(err, io.EOF) {
		return Config{}, fmt.Errorf("learn config: %w", err)
	}
	return c, c.Validate()
}

// Validate checks every value.
func (c Config) Validate() error {
	for _, t := range []Threshold{c.Threshold, c.Improve} {
		if t.MinCount < 2 || t.MinDistinctDays < 2 || t.MinDistinctDays > t.MinCount {
			return errors.New("learn config: thresholds need min_count >= min_distinct_days >= 2")
		}
	}
	if c.WindowDays < 1 || c.MaxSuggestions < 1 || c.IDLength < 4 || c.IDLength > 32 {
		return errors.New("learn config: window_days, max_suggestions and id_length are out of range")
	}
	return nil
}
