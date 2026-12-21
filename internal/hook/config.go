package hook

import (
	"bytes"
	_ "embed" // hook.yml and texts.yml are part of the binary.
	"errors"
	"fmt"
	"strconv"
	"time"

	"go.yaml.in/yaml/v3"

	"github.com/lukassto/zaslon/internal/textcat"
)

//go:embed hook.yml
var configYAML []byte

//go:embed texts.yml
var textsYAML []byte

// Config holds the tunable values of the adapter.
type Config struct {
	Timeout struct {
		Default time.Duration `yaml:"default"`
		Max     time.Duration `yaml:"max"`
		Env     string        `yaml:"env"`
	} `yaml:"timeout"`
	// Denial limits the text that explains a deny or ask to the agent.
	Denial struct {
		// MaxRunes is the length the whole text should stay within. The fix
		// line is shortened to fit, down to MinFixRunes.
		MaxRunes    int `yaml:"max_runes"`
		MinFixRunes int `yaml:"min_fix_runes"`
		// MaxCommandRunes is the length of the Command line of an ask.
		MaxCommandRunes int `yaml:"max_command_runes"`
		// NoCommandRules are rule ids whose ask does not repeat the command,
		// because the command carries a value that untrusted output planted.
		NoCommandRules []string `yaml:"no_command_rules"`
		// MaxSegmentRunes is the length of the part of a compound command that a
		// denial names. A longer part is cut and ends in "...".
		MaxSegmentRunes int `yaml:"max_segment_runes"`
		// MaxValues is how many values a denial names.
		MaxValues int `yaml:"max_values"`
		// NoValueRulePrefixes are rule id prefixes of secret rules. Their denials
		// never show the text of a part of the command, because it may hold the
		// secret, and never name a value.
		NoValueRulePrefixes []string `yaml:"no_value_rule_prefixes"`
	} `yaml:"denial"`
	// Events maps the command line event ("pre") to the host event name.
	Events map[string]string `yaml:"events"`

	texts *textcat.Catalog
}

// Defaults loads and validates the embedded configuration.
func Defaults() (Config, error) { return parseConfig(configYAML, textsYAML) }

// MustDefaults is Defaults for callers without an error path. A unit test
// proves the embedded files valid, so a failure is a broken build.
func MustDefaults() Config {
	c, err := Defaults()
	if err != nil {
		panic(err)
	}
	return c
}

func parseConfig(data, texts []byte) (Config, error) {
	var c Config
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&c); err != nil {
		return Config{}, fmt.Errorf("hook defaults: %w", err)
	}
	// Values arrive sanitised from the call sites, the catalogue only inserts.
	cat, err := textcat.Parse(texts, func(s string) string { return s })
	if err != nil {
		return Config{}, fmt.Errorf("hook texts: %w", err)
	}
	c.texts = cat
	if err := c.validate(); err != nil {
		return Config{}, fmt.Errorf("hook defaults: %w", err)
	}
	return c, nil
}

func (c *Config) validate() error {
	var errs []error
	if c.Timeout.Default <= 0 || c.Timeout.Max < c.Timeout.Default {
		errs = append(errs, errors.New("timeout.default must be positive and not above timeout.max"))
	}
	if c.Denial.MaxRunes <= 0 || c.Denial.MinFixRunes <= 0 || c.Denial.MaxCommandRunes <= 0 {
		errs = append(errs, errors.New("denial.max_runes, denial.min_fix_runes and denial.max_command_runes must be positive"))
	}
	d := &c.Denial
	if d.MaxSegmentRunes <= 0 || d.MaxValues <= 0 {
		errs = append(errs, errors.New("denial.max_segment_runes and denial.max_values must be positive"))
	}
	if c.Timeout.Env == "" {
		errs = append(errs, errors.New("timeout.env is empty"))
	}
	for _, want := range []string{"pre", "post"} {
		if c.Events[want] == "" {
			errs = append(errs, fmt.Errorf("events.%s is missing", want))
		}
	}
	return errors.Join(errs...)
}

// Text renders a text of the catalogue.
func (c *Config) Text(id string, kv ...string) string { return c.texts.Text(id, kv...) }

func (c *Config) errorf(id string, cause error, kv ...string) error {
	return c.texts.Errorf(id, cause, kv...)
}

// HostEvent maps the command line event to the host's event name. The host
// names themselves are accepted too.
func (c *Config) HostEvent(event string) (string, bool) {
	if name, ok := c.Events[event]; ok {
		return name, true
	}
	for _, name := range c.Events {
		if event == name {
			return name, true
		}
	}
	return "", false
}

// mebibytes renders a byte count for a message.
func mebibytes(n int) string { return strconv.Itoa(n>>20) + " MiB" }
