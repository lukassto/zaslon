package view

import (
	"bytes"
	_ "embed" // view.yaml is part of the binary.
	"errors"
	"fmt"
	"io"
	"time"

	"go.yaml.in/yaml/v3"
)

//go:embed data/view.yaml
var viewYAML []byte

// Severity is an OTLP severity number and its text.
type Severity struct {
	Number int    `yaml:"number"`
	Text   string `yaml:"text"`
}

// Config is the typed form of data/view.yaml.
type Config struct {
	DefaultLimit int           `yaml:"default_limit"`
	FollowPoll   time.Duration `yaml:"follow_poll"`
	BucketLayout string        `yaml:"bucket_layout"`
	CSVHeader    []string      `yaml:"csv_header"`
	OTLP         struct {
		Scope    string              `yaml:"scope"`
		Service  string              `yaml:"service"`
		Severity map[string]Severity `yaml:"severity"`
	} `yaml:"otlp"`
}

// DefaultConfig returns the embedded, validated configuration.
func DefaultConfig() (Config, error) {
	var c Config
	dec := yaml.NewDecoder(bytes.NewReader(viewYAML))
	dec.KnownFields(true)
	if err := dec.Decode(&c); err != nil && !errors.Is(err, io.EOF) {
		return Config{}, fmt.Errorf("view config: %w", err)
	}
	if c.DefaultLimit < 1 || c.FollowPoll <= 0 || c.BucketLayout == "" || len(c.CSVHeader) == 0 || c.OTLP.Scope == "" {
		return Config{}, errors.New("view config: a value is missing")
	}
	if _, ok := c.OTLP.Severity["other"]; !ok {
		return Config{}, errors.New("view config: severity needs an \"other\" entry")
	}
	return c, nil
}
