package doctor

import (
	"bytes"
	_ "embed" // doctor.yml and texts.yml are part of the binary.
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"go.yaml.in/yaml/v3"

	"github.com/lukassto/zaslon/internal/textcat"
)

//go:embed doctor.yml
var configYAML []byte

//go:embed texts.yml
var textsYAML []byte

// Probe is one synthetic tool call of the self test.
type Probe struct {
	Tool string `yaml:"tool"`
	// CommandParts are joined into the command, so a scanner that looks for
	// credential reads does not trip over this file.
	CommandParts []string `yaml:"command_parts"`
}

// OpaqueSource is a managed settings source that a file reader cannot see.
type OpaqueSource struct {
	ID string `yaml:"id"`
	// Kind is "file" for a source whose presence can be seen on disk and
	// "registry" for one that cannot be asked at all.
	Kind   string `yaml:"kind"`
	Path   string `yaml:"path"`
	Domain string `yaml:"domain"`
}

// Config holds every parameter of the host checks.
type Config struct {
	Host struct {
		ClaudeCommand         string        `yaml:"claude_command"`
		VersionArgs           []string      `yaml:"version_args"`
		VersionTimeout        time.Duration `yaml:"version_timeout"`
		InstallHint           string        `yaml:"install_hint"`
		VersionPattern        string        `yaml:"version_pattern"`
		ExactMatcherPattern   string        `yaml:"exact_matcher_pattern"`
		MatcherNameSeparators string        `yaml:"matcher_name_separators"`
		MaxCommandOutput      int           `yaml:"max_command_output_bytes"`
		RequiredTools         []string      `yaml:"required_tools"`
		GuardedEnvPrefix      string        `yaml:"guarded_env_prefix"`
		HomeEnv               string        `yaml:"home_env_name"`
		RiskyEnvNames         []string      `yaml:"risky_env_names"`
		RiskyEnvPrefixes      []string      `yaml:"risky_env_prefixes"`
		ModeExec              octal         `yaml:"mode_exec"`
		ModeWorldWrite        octal         `yaml:"mode_world_write"`
		ModeGroupWrite        octal         `yaml:"mode_group_write"`
		ModeOwnerWrite        octal         `yaml:"mode_owner_write"`
	} `yaml:"host"`
	Selftest struct {
		Timeout         time.Duration `yaml:"timeout"`
		MaxOutput       int           `yaml:"max_output_bytes"`
		TempPattern     string        `yaml:"temp_pattern"`
		SessionID       string        `yaml:"session_id"`
		ToolUseID       string        `yaml:"tool_use_id"`
		PermissionMode  string        `yaml:"permission_mode"`
		StateSubdir     string        `yaml:"state_subdir"`
		AuditFile       string        `yaml:"audit_file"`
		PassthroughEnv  []string      `yaml:"passthrough_env"`
		HomeEnv         []string      `yaml:"home_env"`
		StateEnv        string        `yaml:"state_env"`
		AuditEnv        string        `yaml:"audit_env"`
		ProjectEnv      string        `yaml:"project_env"`
		ConfigEnv       string        `yaml:"config_env"`
		Benign          Probe         `yaml:"benign"`
		Dangerous       Probe         `yaml:"dangerous"`
		GuardedDecision []string      `yaml:"guarded_decisions"`
		QuoteRunes      int           `yaml:"quote_runes"`
	} `yaml:"selftest"`
	Sandbox       SandboxConfig             `yaml:"sandbox"`
	OpaqueSources map[string][]OpaqueSource `yaml:"opaque_sources"`

	versionRe *regexp.Regexp
	exactRe   *regexp.Regexp
	texts     *textcat.Catalog
}

// octal is a permission mask written as an octal string.
type octal uint32

// UnmarshalYAML implements yaml.Unmarshaler.
func (o *octal) UnmarshalYAML(n *yaml.Node) error {
	v, err := strconv.ParseUint(n.Value, 8, 32)
	if err != nil {
		return fmt.Errorf("line %d: %q is not an octal mask", n.Line, n.Value)
	}
	*o = octal(v)
	return nil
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
		return Config{}, fmt.Errorf("doctor defaults: %w", err)
	}
	cat, err := textcat.Parse(texts, nil)
	if err != nil {
		return Config{}, fmt.Errorf("doctor texts: %w", err)
	}
	c.texts = cat
	if err := c.compile(); err != nil {
		return Config{}, fmt.Errorf("doctor defaults: %w", err)
	}
	return c, nil
}

// compile builds the patterns and checks the values.
func (c *Config) compile() error {
	var errs []error
	var err error
	if c.versionRe, err = regexp.Compile(c.Host.VersionPattern); err != nil {
		errs = append(errs, fmt.Errorf("host.version_pattern: %w", err))
	} else if c.versionRe.NumSubexp() != 3 {
		errs = append(errs, errors.New("host.version_pattern needs three groups"))
	}
	if c.exactRe, err = regexp.Compile(c.Host.ExactMatcherPattern); err != nil {
		errs = append(errs, fmt.Errorf("host.exact_matcher_pattern: %w", err))
	}
	return errors.Join(append(errs, c.validate()...)...)
}

func (c *Config) validate() []error {
	var errs []error
	h := &c.Host
	if h.ClaudeCommand == "" || len(h.VersionArgs) == 0 || h.InstallHint == "" || len(h.RequiredTools) == 0 {
		errs = append(errs, errors.New("host.claude_command, version_args, install_hint and required_tools must be set"))
	}
	if len(h.RiskyEnvNames) == 0 || len(h.RiskyEnvPrefixes) == 0 {
		errs = append(errs, errors.New("host.risky_env_names and risky_env_prefixes must be set"))
	}
	errs = append(errs, c.validateLimits()...)
	errs = append(errs, c.validateSelftest()...)
	errs = append(errs, c.Sandbox.validate()...)
	return append(errs, c.validateSources()...)
}

func (c *Config) validateLimits() []error {
	var errs []error
	h, s := &c.Host, &c.Selftest
	if h.VersionTimeout <= 0 || h.MaxCommandOutput <= 0 || s.Timeout <= 0 || s.MaxOutput <= 0 || s.QuoteRunes <= 0 {
		errs = append(errs, errors.New("the timeouts and size limits must be positive"))
	}
	if h.ModeExec == 0 || h.ModeWorldWrite == 0 || h.ModeGroupWrite == 0 || h.ModeOwnerWrite == 0 {
		errs = append(errs, errors.New("the permission masks must not be zero"))
	}
	return errs
}

func (c *Config) validateSources() []error {
	var errs []error
	for goos, list := range c.OpaqueSources {
		for _, o := range list {
			if o.ID == "" || o.Path == "" || (o.Kind != kindFile && o.Kind != "registry") {
				errs = append(errs, fmt.Errorf("opaque_sources.%s: %q needs an id, a path and the kind file or registry", goos, o.ID))
			}
		}
	}
	if len(c.Selftest.GuardedDecision) == 0 || len(c.Selftest.HomeEnv) == 0 {
		errs = append(errs, errors.New("selftest.guarded_decisions and home_env must not be empty"))
	}
	return errs
}

func (c *Config) validateSelftest() []error {
	var errs []error
	s := &c.Selftest
	if s.TempPattern == "" || s.SessionID == "" || s.StateEnv == "" || s.AuditEnv == "" || s.StateSubdir == "" || s.AuditFile == "" {
		errs = append(errs, errors.New("selftest names and environment variables must be set"))
	}
	for name, p := range map[string]Probe{"benign": s.Benign, "dangerous": s.Dangerous} {
		if p.Tool == "" || len(p.CommandParts) == 0 {
			errs = append(errs, fmt.Errorf("selftest.%s needs a tool and command_parts", name))
		}
	}
	return errs
}

// Text renders a text of the catalogue.
func (c *Config) Text(id string, kv ...string) string { return c.texts.Text(id, kv...) }

// marked returns the configuration with texts that render as marks of their
// id and parameters, for the dashboard to word them, see [Decode].
func (c Config) marked(on bool) Config {
	if on {
		c.texts = c.texts.Marked()
	}
	return c
}

// terminalOnly are the ids that only the text report of a terminal uses: the
// badges, the summary line and its words. The JSON report and the dashboard
// carry the status as a code and count it themselves, so they need no
// translation.
func terminalOnly() []string { return []string{"badge.", "render.", "word."} }

// TextIDs returns the ids of every text that a check result can carry, sorted.
// The titles are among them. The terminal report's own words are not.
func TextIDs() []string {
	var out []string
	for _, id := range MustDefaults().texts.Keys() {
		if !slices.ContainsFunc(terminalOnly(), func(p string) bool { return strings.HasPrefix(id, p) }) {
			out = append(out, id)
		}
	}
	return out
}

// Decode words the texts of a report that was made with [Env.MessageIDs]. The
// ids of the doctor's own texts are worded with the template that lookup
// returns, or in English when it has none. lookup also supplies the templates
// of the ids that Zaslon's own checks bring from the message catalogue. Text
// that is not a mark comes back unchanged.
func Decode(text string, lookup func(id string) (string, bool)) string {
	own := MustDefaults().texts
	return textcat.Decode(text, func(id string) (string, bool) {
		if lookup != nil {
			if t, ok := lookup(id); ok {
				return t, true
			}
		}
		return own.Template(id)
	})
}
