package improve

import (
	"bytes"
	_ "embed" // The destination and limits are part of the binary.
	"errors"
	"fmt"
	"io"
	"net/url"
	"strings"

	"go.yaml.in/yaml/v3"
)

//go:embed data/improve.yaml
var configYAML []byte

// Config says where a report goes.
type Config struct {
	Issue  Issue           `yaml:"issue"`
	Kinds  map[string]Kind `yaml:"kinds"`
	NoRule string          `yaml:"no_rule"`
}

// Issue describes the issue form.
type Issue struct {
	BaseURL       string `yaml:"base_url"`
	Template      string `yaml:"template"`
	MaxURLBytes   int    `yaml:"max_url_bytes"`
	MaxFieldBytes int    `yaml:"max_field_bytes"`
}

func (i Issue) validate() error {
	u, err := url.Parse(i.BaseURL)
	if err != nil || strings.ContainsAny(i.BaseURL, "{}") || u.Scheme != "https" || u.Host == "" || i.Template == "" {
		return errors.New("improve config: issue needs an https base_url and a template")
	}
	if i.MaxURLBytes < 500 || i.MaxFieldBytes < 100 {
		return errors.New("improve config: limits are out of range")
	}
	return nil
}

// Kind is a kind of feedback: the label of the form's dropdown and the title.
type Kind struct {
	Label string `yaml:"label"`
	Title string `yaml:"title"`
}

// Kind names of the report.
const (
	KindFalseAlarm = "false_alarm"
	KindMissed     = "missed"
)

// DefaultConfig returns the embedded, validated configuration.
// repository is the owner/name of the repository that receives the reports,
// the default of the update repository.
func DefaultConfig(repository string) (Config, error) { return ParseConfig(configYAML, repository) }

// ParseConfig decodes YAML with unknown keys rejected, fills the {repository}
// placeholder of the issue address and validates the result.
func ParseConfig(data []byte, repository string) (Config, error) {
	var c Config
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&c); err != nil && !errors.Is(err, io.EOF) {
		return Config{}, fmt.Errorf("improve config: %w", err)
	}
	c.Issue.BaseURL = strings.ReplaceAll(c.Issue.BaseURL, "{repository}", repository)
	return c, c.Validate()
}

// Validate checks every value.
func (c Config) Validate() error {
	if err := c.Issue.validate(); err != nil {
		return err
	}
	if c.NoRule == "" {
		return errors.New("improve config: no_rule is required")
	}
	for _, name := range []string{KindFalseAlarm, KindMissed} {
		if k, ok := c.Kinds[name]; !ok || k.Label == "" || k.Title == "" {
			return fmt.Errorf("improve config: kind %q needs a label and a title", name)
		}
	}
	return nil
}
