package presence

import (
	"bytes"
	_ "embed" // presence.yaml is part of the binary.
	"errors"
	"fmt"
	"io"
	"path"
	"time"

	"go.yaml.in/yaml/v3"
)

//go:embed data/presence.yaml
var presenceYAML []byte

// Strength says what a provider can tell apart.
type Strength string

// The two strengths. Strong beats weak.
const (
	Weak   Strength = "weak"
	Strong Strength = "strong"
	// Auto is for a terminal command only: Strong where a strong provider is
	// available on this machine, else Weak. See Chain.Resolve.
	Auto Strength = "auto"
)

// Rank orders the strengths. An unknown name ranks above Strong, so a value
// nobody validated never passes a check.
func (s Strength) Rank() int {
	switch s {
	case Weak:
		return 1
	case Strong:
		return 2
	case Auto:
		// Not a strength of a provider: it ranks with the unknown names.
	}
	return 3
}

// Names of the providers that exist.
const (
	LocalAuth = "localauth"
	Polkit    = "polkit"
	Terminal  = "terminal"
)

// Entry is one provider of the order in the YAML.
type Entry struct {
	Name     string   `yaml:"name"`
	Strength Strength `yaml:"strength"`
	GOOS     []string `yaml:"goos"`
}

// Config is the typed form of data/presence.yaml.
type Config struct {
	Version     int  `yaml:"version"`
	Required    bool `yaml:"required"`
	MinStrength struct {
		Terminal Strength `yaml:"terminal"`
		UI       Strength `yaml:"ui"`
	} `yaml:"min_strength"`
	Timeout   time.Duration `yaml:"timeout"`
	Providers []Entry       `yaml:"providers"`
	Grace     GraceConfig   `yaml:"grace"`
	Reason    struct {
		Prefix    string `yaml:"prefix"`
		MaxLength int    `yaml:"max_length"`
	} `yaml:"reason"`
	LocalAuth struct {
		Tool string `yaml:"tool"`
	} `yaml:"localauth"`
	Polkit struct {
		Tool     string `yaml:"tool"`
		ActionID string `yaml:"action_id"`
	} `yaml:"polkit"`
}

// GraceConfig is the grace window of data/presence.yaml.
type GraceConfig struct {
	Default    time.Duration `yaml:"default"`
	Max        time.Duration `yaml:"max"`
	File       string        `yaml:"file"`
	MaxRecords int           `yaml:"max_records"`
	TokenBytes int           `yaml:"token_bytes"`
	ClockSkew  time.Duration `yaml:"clock_skew"`
}

// Window returns the window for a setting from the managed file: a negative
// value means that the file says nothing, and the default applies. The result
// never exceeds Max.
func (g GraceConfig) Window(managed time.Duration) time.Duration {
	w := g.Default
	if managed >= 0 {
		w = managed
	}
	return min(w, g.Max)
}

// DefaultConfig returns the embedded, validated configuration.
func DefaultConfig() (Config, error) { return ParseConfig(presenceYAML) }

// ParseConfig decodes YAML with unknown keys rejected and validates the result.
func ParseConfig(data []byte) (Config, error) {
	var c Config
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&c); err != nil && !errors.Is(err, io.EOF) {
		return Config{}, fmt.Errorf("presence config: %w", err)
	}
	return c, c.validate()
}

// knownProvider says whether the name is one of the providers that exist.
func knownProvider(name string) bool {
	switch name {
	case LocalAuth, Polkit, Terminal:
		return true
	}
	return false
}

// validate checks the values the code relies on: the first problem found is
// the error.
func (c Config) validate() error {
	checks := []func() error{c.validateScalars, c.validateGrace, c.validateProviders}
	for _, check := range checks {
		if err := check(); err != nil {
			return err
		}
	}
	return nil
}

func (c Config) validateScalars() error {
	switch {
	case c.Version < 1:
		return errors.New("presence config: version must be positive")
	case c.Timeout < time.Second:
		return errors.New("presence config: timeout must be at least a second")
	case len(c.Providers) == 0:
		return errors.New("presence config: no providers")
	case c.Reason.MaxLength < 20:
		return errors.New("presence config: reason.max_length is too small")
	case !validStrength(c.MinStrength.Terminal) && c.MinStrength.Terminal != Auto || !validStrength(c.MinStrength.UI):
		return errors.New("presence config: min_strength must be weak or strong")
	case !path.IsAbs(c.LocalAuth.Tool) || !path.IsAbs(c.Polkit.Tool):
		return errors.New("presence config: tools must be absolute paths")
	}
	return nil
}

func (c Config) validateGrace() error {
	g := c.Grace
	if g.Max <= 0 || g.Default < 0 || g.Default > g.Max || g.MaxRecords < 1 || g.TokenBytes < 16 || g.File == "" || g.ClockSkew < 0 {
		return errors.New("presence config: grace parameters are out of range")
	}
	if c.Polkit.ActionID == "" {
		return errors.New("presence config: polkit.action_id is empty")
	}
	return nil
}

func (c Config) validateProviders() error {
	seen := map[string]bool{}
	for _, e := range c.Providers {
		if !knownProvider(e.Name) || !validStrength(e.Strength) || seen[e.Name] {
			return fmt.Errorf("presence config: provider %q is unknown, repeated or has no valid strength", e.Name)
		}
		seen[e.Name] = true
	}
	return nil
}

func validStrength(s Strength) bool { return s == Weak || s == Strong }
