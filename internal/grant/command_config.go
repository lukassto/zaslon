package grant

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
)

// CommandConfig holds the limits of command grants, see [Config.Command].
type CommandConfig struct {
	Expiry          Expiry            `yaml:"expiry"`
	MaxPatternBytes int               `yaml:"max_pattern_bytes"`
	ShapeTool       string            `yaml:"shape_tool"`
	WordPattern     string            `yaml:"word_pattern"`
	FlagPattern     string            `yaml:"flag_pattern"`
	URLPattern      string            `yaml:"url_pattern"`
	URLExample      string            `yaml:"url_example"`
	Placeholders    map[string]string `yaml:"placeholders"`
	Metachars       string            `yaml:"metachars"`
	Carriers        []string          `yaml:"carriers"`
	CarrierWords    []string          `yaml:"carrier_words"`
}

// validate checks the values.
func (c CommandConfig) validate() error {
	for _, check := range []func() error{c.validateLimits, c.validateLists, c.validatePatterns, c.validatePlaceholders} {
		if err := check(); err != nil {
			return err
		}
	}
	return nil
}

func (c CommandConfig) validateLimits() error {
	e := c.Expiry
	if e.Min <= 0 || e.Default < e.Min || e.Max < e.Default {
		return errors.New("command.expiry needs 0 < min <= default <= max")
	}
	if c.MaxPatternBytes < 16 || c.ShapeTool == "" || c.Metachars == "" || c.URLExample == "" {
		return errors.New("command needs max_pattern_bytes (at least 16), shape_tool, metachars and url_example")
	}
	return nil
}

func (c CommandConfig) validateLists() error {
	if len(c.Placeholders) == 0 || len(c.Carriers) == 0 || len(c.CarrierWords) == 0 {
		return errors.New("command needs placeholders, carriers and carrier_words")
	}
	return nil
}

func (c CommandConfig) validatePlaceholders() error {
	for p, example := range c.Placeholders {
		if !strings.HasPrefix(p, "<") || !strings.HasSuffix(p, ">") || example == "" {
			return fmt.Errorf("command.placeholders: %q needs the form <name> and an example", p)
		}
	}
	return nil
}

func (c CommandConfig) validatePatterns() error {
	for name, p := range map[string]string{"word_pattern": c.WordPattern, "flag_pattern": c.FlagPattern, "url_pattern": c.URLPattern} {
		if _, err := regexp.Compile(p); err != nil || p == "" {
			return fmt.Errorf("command.%s is not a pattern", name)
		}
	}
	return nil
}

// ClampCommandExpiry applies the default to zero and checks the bounds of a
// command grant. A lifetime above the maximum is an error: only a forever
// grant outlives it.
func (c Config) ClampCommandExpiry(d time.Duration) (time.Duration, error) {
	e := c.Command.Expiry
	if d == 0 {
		return e.Default, nil
	}
	if d < e.Min || d > e.Max {
		return 0, &ExpiryError{Min: e.Min, Max: e.Max}
	}
	return d, nil
}
