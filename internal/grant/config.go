package grant

import (
	"bytes"
	_ "embed" // The limits are part of the binary, so they can never be missing.
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"
	"time"

	"go.yaml.in/yaml/v3"
)

//go:embed data/grant.yaml
var configYAML []byte

// selfProtectPrefix is the pack of the guard's own rules. Only a rule of it
// that names its paths may be relaxed.
const selfProtectPrefix = "selfprotect."

// ruleIDPattern is the shape of a rule id: a pack and a name.
var ruleIDPattern = regexp.MustCompile(`^[a-z][a-z0-9_]*\.[a-z0-9][a-z0-9._-]*$`)

// Config holds the limits of grants.
type Config struct {
	FileName  string `yaml:"file_name"`
	IDLength  int    `yaml:"id_length"`
	MaxActive int    `yaml:"max_active"`
	Expiry    Expiry `yaml:"expiry"`
	// Retain bounds how long and how many expired grants stay in the file so a
	// client can show them.
	Retain Retain `yaml:"retain"`
	// MinPrefix is the shortest id prefix that names a grant.
	MinPrefix int   `yaml:"min_prefix"`
	Globs     Globs `yaml:"globs"`
	// Rules are the rules a grant may relax.
	Rules []Rule `yaml:"rules"`
	// NeverPrefixes name the rules that can never be on the list.
	NeverPrefixes []string `yaml:"never_prefixes"`
	// ProtectedPaths are refused as a scope, see [Config.ResolveScope].
	ProtectedPaths []string `yaml:"protected_paths"`
}

// Expiry bounds the lifetime of a grant that is not forever.
type Expiry struct {
	Default time.Duration `yaml:"default"`
	Min     time.Duration `yaml:"min"`
	Max     time.Duration `yaml:"max"`
}

// Retain says how long expired grants stay in the file for display. They never
// relax anything: only an active grant is matched.
type Retain struct {
	ExpiredFor time.Duration `yaml:"expired_for"`
	ExpiredMax int           `yaml:"expired_max"`
}

// Globs bounds the path globs of a grant.
type Globs struct {
	Max      int `yaml:"max"`
	MaxBytes int `yaml:"max_bytes"`
}

// Rule is one rule a grant may relax.
type Rule struct {
	ID string `yaml:"id"`
	// OnlyPaths, when set, limits the relaxation to writes to these paths, in
	// the glob form of a grant. The other paths of the rule keep their verdict.
	OnlyPaths []string `yaml:"only_paths"`
}

// DefaultConfig returns the embedded, validated configuration.
func DefaultConfig() (Config, error) { return ParseConfig(configYAML) }

// ParseConfig decodes YAML with unknown keys rejected and validates the result.
func ParseConfig(data []byte) (Config, error) {
	var c Config
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&c); err != nil && !errors.Is(err, io.EOF) {
		return Config{}, fmt.Errorf("grant config: %w", err)
	}
	return c, c.Validate()
}

// Validate checks every value.
func (c Config) Validate() error {
	for _, bad := range []string{c.badNames(), c.badLimits(), c.badRules()} {
		if bad != "" {
			return errors.New("grant config: " + bad)
		}
	}
	return nil
}

func (c Config) badNames() string {
	switch {
	case c.FileName == "" || strings.ContainsAny(c.FileName, `/\`):
		return "file_name must be a plain name"
	case len(c.NeverPrefixes) == 0:
		return "never_prefixes is required"
	}
	return ""
}

func (c Config) badLimits() string {
	e := c.Expiry
	switch {
	case c.IDLength < 8 || c.IDLength > 32:
		return "id_length must be between 8 and 32"
	case c.MinPrefix < 4 || c.MinPrefix > c.IDLength:
		return "min_prefix must be between 4 and id_length"
	case c.Retain.ExpiredFor < 0 || c.Retain.ExpiredMax < 0:
		return "retain must not be negative"
	case c.MaxActive < 1 || c.Globs.Max < 1 || c.Globs.MaxBytes < 1:
		return "max_active and the glob limits must be positive"
	case e.Min <= 0 || e.Default < e.Min || e.Max < e.Default:
		return "expiry needs 0 < min <= default <= max"
	}
	return ""
}

func (c Config) badRules() string {
	if len(c.Rules) == 0 {
		return "rules must name at least one rule"
	}
	for _, r := range c.Rules {
		switch {
		case !ruleIDPattern.MatchString(r.ID):
			return fmt.Sprintf("rule %q is not a rule id", r.ID)
		case c.never(r.ID):
			return fmt.Sprintf("rule %s can never be relaxed by a grant", r.ID)
		case strings.HasPrefix(r.ID, selfProtectPrefix) && len(r.OnlyPaths) == 0:
			return fmt.Sprintf("rule %s guards the guard and needs only_paths", r.ID)
		}
		if _, err := c.CheckGlobs(r.OnlyPaths, true); err != nil {
			return fmt.Sprintf("rule %s: only_paths: %v", r.ID, err)
		}
	}
	return ""
}

func (c Config) never(rule string) bool {
	for _, p := range c.NeverPrefixes {
		if strings.HasPrefix(rule, p) {
			return true
		}
	}
	return false
}

// RuleByID returns the listed rule.
func (c Config) RuleByID(id string) (Rule, bool) {
	for _, r := range c.Rules {
		if r.ID == id {
			return r, true
		}
	}
	return Rule{}, false
}

// RuleIDs lists the rules a grant may relax, in the order of the file.
func (c Config) RuleIDs() []string {
	ids := make([]string, len(c.Rules))
	for i, r := range c.Rules {
		ids[i] = r.ID
	}
	return ids
}

// ClampExpiry applies the default to zero and checks the bounds. A lifetime
// above the maximum is an error: only a forever grant outlives it.
func (c Config) ClampExpiry(d time.Duration) (time.Duration, error) {
	if d == 0 {
		return c.Expiry.Default, nil
	}
	if d < c.Expiry.Min || d > c.Expiry.Max {
		return 0, &ExpiryError{Min: c.Expiry.Min, Max: c.Expiry.Max}
	}
	return d, nil
}

// ExpiryError says that a lifetime is out of bounds.
type ExpiryError struct{ Min, Max time.Duration }

func (e *ExpiryError) Error() string {
	return fmt.Sprintf("grant: the lifetime must be between %s and %s", e.Min, e.Max)
}
