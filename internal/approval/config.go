package approval

import (
	"bytes"
	_ "embed" // The limits are part of the binary, so they can never be missing.
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	"go.yaml.in/yaml/v3"
)

//go:embed data/approval.yaml
var configYAML []byte

// Config holds the limits of approvals.
type Config struct {
	FileName  string `yaml:"file_name"`
	IDLength  int    `yaml:"id_length"`
	MaxActive int    `yaml:"max_active"`
	Expiry    Expiry `yaml:"expiry"`
	// LearnedExpiry bounds the lifetime of a learned approval. Its maximum
	// is above the typed maximum because the audit log evidence backs it.
	LearnedExpiry LearnedExpiry `yaml:"learned_expiry"`
	// Guard names what makes a call reach the guard, see [Config.TouchesGuard].
	Guard GuardCfg `yaml:"guard"`
	// Release bounds the scoped releases of a directory or a session.
	Release ReleaseCfg `yaml:"release"`
	// Probation is the watch over new approvals, see [ProbationCfg].
	Probation     ProbationCfg `yaml:"probation"`
	NeverPrefixes []string     `yaml:"never_prefixes"`
	PackSeparator string       `yaml:"pack_separator"`
	Shape         ShapeCfg     `yaml:"shape"`
}

// Expiry bounds the lifetime of an approval.
type Expiry struct {
	Default time.Duration `yaml:"default"`
	Min     time.Duration `yaml:"min"`
	Max     time.Duration `yaml:"max"`
}

// LearnedExpiry bounds the lifetime of a learned approval.
type LearnedExpiry struct {
	Default time.Duration `yaml:"default"`
	Max     time.Duration `yaml:"max"`
}

// GuardCfg lists the commands and words that name the guard and its approvals.
type GuardCfg struct {
	Commands []string `yaml:"commands"`
	Words    []string `yaml:"words"`
}

// ReleaseCfg bounds scoped releases and names the rules they never lower.
type ReleaseCfg struct {
	Expiry ReleaseExpiry `yaml:"expiry"`
	// UIMaxPerDay caps the releases a client creates with --ui-confirmed in 24 hours.
	UIMaxPerDay int `yaml:"ui_max_per_day"`
	// NeverPrefixes and NeverRules name the credential and secret rules that
	// stay asks inside a release, on top of [Config.NeverPrefixes].
	NeverPrefixes []string `yaml:"never_prefixes"`
	NeverRules    []string `yaml:"never_rules"`
}

// ReleaseExpiry bounds the lifetime of a release. The minimum is Expiry.Min.
type ReleaseExpiry struct {
	Default time.Duration `yaml:"default"`
	Max     time.Duration `yaml:"max"`
}

// ShapeCfg bounds what a shape keeps as written.
type ShapeCfg struct {
	LiteralPositionals int `yaml:"literal_positionals"`
	MaxLiteral         int `yaml:"max_literal"`
	MaxFlag            int `yaml:"max_flag"`
	MaxShape           int `yaml:"max_shape"`
	// ShellTools are the tools whose command is a Bash command line. They
	// share the shapes of Bash, so one approval covers the command in either.
	// Bash itself needs no entry.
	ShellTools []string `yaml:"shell_tools"`
}

// DefaultConfig returns the embedded, validated configuration.
func DefaultConfig() (Config, error) { return ParseConfig(configYAML) }

// ParseConfig decodes YAML with unknown keys rejected and validates the result.
func ParseConfig(data []byte) (Config, error) {
	var c Config
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&c); err != nil && !errors.Is(err, io.EOF) {
		return Config{}, fmt.Errorf("approval config: %w", err)
	}
	return c, c.Validate()
}

// Validate checks every value.
func (c Config) Validate() error {
	for _, bad := range []string{c.badNames(), c.badLimits(), c.badExpiry(), c.badShape(), c.Probation.validate()} {
		if bad != "" {
			return errors.New("approval config: " + bad)
		}
	}
	return nil
}

func (c Config) badNames() string {
	switch {
	case c.FileName == "" || strings.ContainsAny(c.FileName, `/\`):
		return "file_name must be a plain name"
	case len(c.NeverPrefixes) == 0 || c.PackSeparator == "":
		return "never_prefixes and pack_separator are required"
	}
	return ""
}

func (c Config) badLimits() string {
	if len(c.Guard.Commands) == 0 || len(c.Guard.Words) == 0 {
		return "guard needs commands and words"
	}
	if c.IDLength < 4 || c.IDLength > 32 || c.MaxActive < 1 {
		return "id_length must be 4 to 32 and max_active positive"
	}
	return ""
}

func (c Config) badExpiry() string {
	if c.Expiry.Min <= 0 || c.Expiry.Default < c.Expiry.Min || c.Expiry.Max < c.Expiry.Default {
		return "expiry needs 0 < min <= default <= max"
	}
	if l := c.LearnedExpiry; l.Default < c.Expiry.Min || l.Max < l.Default {
		return "learned_expiry needs expiry.min <= default <= max"
	}
	if r := c.Release; r.Expiry.Default < c.Expiry.Min || r.Expiry.Max < r.Expiry.Default || r.UIMaxPerDay < 1 || len(r.NeverPrefixes) == 0 {
		return "release needs expiry.min <= expiry.default <= expiry.max, a positive ui_max_per_day and never_prefixes"
	}
	return ""
}

func (c Config) badShape() string {
	if c.Shape.LiteralPositionals < 0 || c.Shape.MaxLiteral < 1 || c.Shape.MaxFlag < 2 || c.Shape.MaxShape < 16 {
		return "shape limits are out of range"
	}
	return ""
}

// Eligible says whether a decision of the rule can be approved. The caller has
// checked that the verdict is ask and the session is not tainted.
func (c Config) Eligible(ruleID string) bool {
	if ruleID == "" {
		return false
	}
	for _, p := range c.NeverPrefixes {
		if strings.HasPrefix(ruleID, p) {
			return false
		}
	}
	return strings.Contains(ruleID, c.PackSeparator)
}

// Pack returns the pack of a rule id: the part before the separator.
func (c Config) Pack(ruleID string) string {
	pack, _, _ := strings.Cut(ruleID, c.PackSeparator)
	return pack
}

// ClampExpiry returns d, or the default for zero, and an error outside the bounds.
func (c Config) ClampExpiry(d time.Duration) (time.Duration, error) {
	if d == 0 {
		return c.Expiry.Default, nil
	}
	if d < c.Expiry.Min || d > c.Expiry.Max {
		return 0, fmt.Errorf("expiry %s is outside %s to %s", d, c.Expiry.Min, c.Expiry.Max)
	}
	return d, nil
}

// ClampLearned returns d, or the learned default for zero, and an error
// outside the bounds of a learned approval.
func (c Config) ClampLearned(d time.Duration) (time.Duration, error) {
	if d == 0 {
		return c.LearnedExpiry.Default, nil
	}
	if d < c.Expiry.Min || d > c.LearnedExpiry.Max {
		return 0, fmt.Errorf("expiry %s is outside %s to %s", d, c.Expiry.Min, c.LearnedExpiry.Max)
	}
	return d, nil
}

// ClampRelease returns d, or the release default for zero, and an error
// outside the bounds of a release.
func (c Config) ClampRelease(d time.Duration) (time.Duration, error) {
	if d == 0 {
		return c.Release.Expiry.Default, nil
	}
	if d < c.Expiry.Min || d > c.Release.Expiry.Max {
		return 0, fmt.Errorf("expiry %s is outside %s to %s", d, c.Expiry.Min, c.Release.Expiry.Max)
	}
	return d, nil
}

// ReleaseEligible says whether a release can lower an ask of the rule: the
// rule is one a typed approval may cover, and no credential or secret rule.
func (c Config) ReleaseEligible(ruleID string) bool {
	if !c.Eligible(ruleID) || slices.Contains(c.Release.NeverRules, ruleID) {
		return false
	}
	for _, p := range c.Release.NeverPrefixes {
		if strings.HasPrefix(ruleID, p) {
			return false
		}
	}
	return true
}

// TouchesGuard says whether a call may reach the guard or its approvals, and
// so must stay at its verdict whatever approves it. The doubt counts: a
// command word that is only known at run time, interpreter code on the command
// line (it can build any word from pieces), and any text that spells a guard
// command or, with a computed argument, a guard word.
func (c Config) TouchesGuard(f Footprint) bool {
	if f.GuardRule || f.ComputedWord || f.InlineCode {
		return true
	}
	if slices.ContainsFunc(f.Commands, func(n string) bool { return slices.Contains(c.Guard.Commands, n) }) {
		return true
	}
	for _, t := range f.Texts {
		t = strings.ToLower(t)
		if slices.ContainsFunc(c.Guard.Commands, func(g string) bool { return strings.Contains(t, g) }) {
			return true
		}
		if f.Computed && slices.ContainsFunc(c.Guard.Words, func(w string) bool { return strings.Contains(t, w) }) {
			return true
		}
	}
	return false
}
