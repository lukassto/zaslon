package notify

import (
	"bytes"
	_ "embed" // the defaults and the wording are part of the binary.
	"errors"
	"fmt"
	"io"
	"slices"

	"go.yaml.in/yaml/v3"
)

//go:embed data/notify.yml
var configYAML []byte

//go:embed data/text.yml
var textYAML []byte

// Config is the typed form of data/notify.yml: every limit and default.
type Config struct {
	Version     int                 `yaml:"version"`
	Files       FilesConfig         `yaml:"files"`
	Limits      LimitsConfig        `yaml:"limits"`
	Retry       RetryConfig         `yaml:"retry"`
	Defaults    DefaultsConfig      `yaml:"defaults"`
	Digest      DigestConfig        `yaml:"digest"`
	Bounds      BoundsConfig        `yaml:"bounds"`
	Credentials CredentialsConf     `yaml:"credentials"`
	Types       map[string]FieldSet `yaml:"types"`
	Channels    ChannelsConfig      `yaml:"channels"`
	TimeLayout  string              `yaml:"time_layout"`
}

// DefaultConfig returns the built-in configuration. The hook process reads the
// table that scripts/genbuiltin compiled from data/notify.yml, so it parses no
// YAML. A build without that table (the bootstrap build of the generator)
// parses the source.
func DefaultConfig() (Config, error) {
	if c := generatedConfig(); c.Version != 0 {
		return c, nil
	}
	return SourceConfig()
}

// SourceConfig parses and validates the embedded data/notify.yml. The generator
// and the tests use it, and it is what the generated table must equal.
func SourceConfig() (Config, error) { return ParseConfig(configYAML) }

// ParseConfig decodes YAML with unknown keys rejected and validates the result.
func ParseConfig(data []byte) (Config, error) {
	var c Config
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&c); err != nil && !errors.Is(err, io.EOF) {
		return Config{}, fmt.Errorf("notify config: %w", err)
	}
	if err := c.validate(); err != nil {
		return Config{}, fmt.Errorf("notify config: %w", err)
	}
	return c, nil
}

func (c Config) validate() error {
	var errs []error
	for name, v := range map[string]string{
		"files.settings": c.Files.Settings, "files.dir": c.Files.Dir, "files.outbox": c.Files.Outbox,
		"files.state": c.Files.State, "files.lock": c.Files.Lock,
		"credentials.keychain_service": c.Credentials.KeychainService, "credentials.security_tool": c.Credentials.SecurityTool,
		"credentials.secret_tool": c.Credentials.SecretTool, "channels.telegram.api": c.Channels.Telegram.API, "time_layout": c.TimeLayout,
	} {
		if v == "" {
			errs = append(errs, fmt.Errorf("%s is empty", name))
		}
	}
	if c.Version < 1 || c.Files.FileMode&0o077 != 0 || c.Files.DirMode&0o077 != 0 {
		errs = append(errs, errors.New("version must be positive and the file modes private"))
	}
	errs = append(errs, c.Digest.validate()...)
	errs = append(errs, c.validateNumbers()...)
	errs = append(errs, c.validateTypes()...)
	return errors.Join(errs...)
}

func (c Config) validateNumbers() []error {
	checks := []struct {
		bad  bool
		text string
	}{
		{c.limitsBad(), "limits must be positive"},
		{c.fieldLimitsBad(), "limits.field_runes and credentials.name_max_runes must be positive"},
		{c.retryBad(), "retry values must be positive"},
		{c.Defaults.RatePer <= 0 || c.Defaults.DedupeWindow < 0, "defaults.rate_per must be positive and defaults.dedupe_window not negative"},
		{c.defaultsOutsideBounds(), "a default is outside its bound"},
		{c.channelLimitsBad(), "the message limits of the channels must be positive"},
	}
	var errs []error
	for _, ck := range checks {
		if ck.bad {
			errs = append(errs, errors.New(ck.text))
		}
	}
	return errs
}

func (c Config) limitsBad() bool {
	l := c.Limits
	return slices.Min([]int64{int64(l.OutboxFiles), l.EventBytes, l.SettingsSize, l.StateBytes, int64(l.StateEntries), l.SecretBytes}) < 1
}

func (c Config) fieldLimitsBad() bool {
	return slices.Min([]int{c.Limits.FieldRunes["rule"], c.Limits.FieldRunes["project"], c.Credentials.NameMaxRunes}) < 1
}

func (c Config) retryBad() bool {
	r := c.Retry
	return min(r.MaxAge, r.LockStale) <= 0 || r.MaxAttempts < 1
}

func (c Config) defaultsOutsideBounds() bool {
	d, b := c.Defaults, c.Bounds
	return !b.Timeout.Contains(d.Timeout) || !b.Lead.Contains(d.Lead) || !b.RateMax.Contains(d.RateMax)
}

func (c Config) channelLimitsBad() bool {
	ch := c.Channels
	return slices.Min([]int{ch.Telegram.MaxUnits, ch.Slack.MaxRunes, ch.Ntfy.MaxRunes, ch.Webhook.MaxRunes}) < 1
}

func (c Config) validateTypes() []error {
	var errs []error
	for _, name := range ChannelTypes() {
		fsd, ok := c.Types[name]
		if !ok || len(fsd.Required) == 0 {
			errs = append(errs, fmt.Errorf("types.%s must list its required fields", name))
			continue
		}
		for _, f := range slices.Concat(fsd.Required, fsd.Optional) {
			if !slices.Contains(allFields(), f) {
				errs = append(errs, fmt.Errorf("types.%s names the unknown field %q", name, f))
			}
		}
	}
	if len(c.Types) != len(ChannelTypes()) {
		errs = append(errs, errors.New("types must list exactly the channel types of the binary"))
	}
	return errs
}
