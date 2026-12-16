package uilog

import (
	"bytes"
	_ "embed"
	"errors"
	"fmt"
	"io/fs"

	"go.yaml.in/yaml/v3"
)

//go:embed data/uilog.yaml
var configYAML []byte

// Config is data/uilog.yaml.
type Config struct {
	Version          int         `yaml:"version"`
	File             string      `yaml:"file"`
	FileMode         fs.FileMode `yaml:"file_mode"`
	MaxBytes         int64       `yaml:"max_bytes"`
	Keep             int         `yaml:"keep"`
	DefaultLevel     string      `yaml:"default_level"`
	TailMaxLines     int         `yaml:"tail_max_lines"`
	TailDefaultLines int         `yaml:"tail_default_lines"`
	ValueMaxBytes    int         `yaml:"value_max_bytes"`
	AllowedFields    []string    `yaml:"allowed_fields"`
}

// DefaultConfig decodes the embedded configuration.
func DefaultConfig() (Config, error) { return ParseConfig(configYAML) }

// ParseConfig decodes strictly and validates.
func ParseConfig(data []byte) (Config, error) {
	var c Config
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&c); err != nil {
		return Config{}, fmt.Errorf("uilog: decode config: %w", err)
	}
	return c, c.Validate()
}

// Validate rejects a configuration that cannot work.
func (c Config) Validate() error {
	if c.Version != 1 || c.File == "" {
		return errors.New("uilog: config version or file is wrong")
	}
	if c.MaxBytes < 1024 || c.Keep < 1 || c.ValueMaxBytes < 1 {
		return errors.New("uilog: size limits are inconsistent")
	}
	if c.TailMaxLines < c.TailDefaultLines || c.TailDefaultLines < 1 || len(c.AllowedFields) == 0 {
		return errors.New("uilog: tail limits or allowed fields are inconsistent")
	}
	if _, err := ParseLevel(c.DefaultLevel); err != nil {
		return err
	}
	return nil
}
