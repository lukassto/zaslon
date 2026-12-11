package learn

import (
	"bytes"
	_ "embed" // The thresholds are part of the binary, so they can never be missing.
	"errors"
	"fmt"
	"io"
	"strings"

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
	UI             UI        `yaml:"ui"`
}

// UI holds the limits of the machine-readable interface of an approval client.
type UI struct {
	// MaxAppliesPerDay caps the learned approvals that `learn --apply
	// --ui-confirmed` creates in any 24 hours. The count comes from the audit log.
	MaxAppliesPerDay int `yaml:"max_applies_per_day"`
	// MatchBudgetMS is the latency `learn --match` aims for on a log of
	// window_days days. Tests and benchmarks hold the code to it.
	MatchBudgetMS int `yaml:"match_budget_ms"`
	// IndexFile and StateFile are plain names in the state directory.
	IndexFile string `yaml:"index_file"`
	StateFile string `yaml:"state_file"`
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
	return c.UI.validate()
}

func (u UI) validate() error {
	if u.MaxAppliesPerDay < 1 || u.MatchBudgetMS < 1 {
		return errors.New("learn config: ui.max_applies_per_day and ui.match_budget_ms must be positive")
	}
	for _, n := range []string{u.IndexFile, u.StateFile} {
		if n == "" || strings.ContainsAny(n, `/\`) || u.IndexFile == u.StateFile {
			return errors.New("learn config: ui.index_file and ui.state_file must be different plain names")
		}
	}
	return nil
}
