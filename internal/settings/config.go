package settings

import (
	"bytes"
	_ "embed" // defaults.yml and texts.yml are part of the binary.
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/lukassto/zaslon/internal/textcat"
)

//go:embed defaults.yml
var defaultsYAML []byte

//go:embed texts.yml
var textsYAML []byte

// mode is a file mode written as an octal string in YAML.
type mode fs.FileMode

// UnmarshalYAML implements yaml.Unmarshaler.
func (m *mode) UnmarshalYAML(n *yaml.Node) error {
	v, err := strconv.ParseUint(n.Value, 8, 32)
	if err != nil || v > 0o777 {
		return fmt.Errorf("line %d: %q is not an octal file mode", n.Line, n.Value)
	}
	*m = mode(v)
	return nil
}

// Event pairs a hook subcommand with the host event it serves.
type Event struct {
	Arg   string `yaml:"arg"`
	Event string `yaml:"event"`
	// Observer marks an event whose hook only watches. The host has no tool
	// matcher for it, and a failure of the hook must never block the user,
	// so it is written without matcher and without onFailure.
	Observer bool `yaml:"observer"`
}

// Config is the host knowledge of this package: file names, locations,
// limits and hook parameters. [Defaults] loads the embedded values.
type Config struct {
	Files struct {
		Folder                 string `yaml:"folder"`
		Settings               string `yaml:"settings"`
		Local                  string `yaml:"local"`
		Managed                string `yaml:"managed"`
		ManagedDropinDir       string `yaml:"managed_dropin_dir"`
		DropinSuffix           string `yaml:"dropin_suffix"`
		ManagedDropinFile      string `yaml:"managed_dropin_file"`
		ManagedDropinSupported bool   `yaml:"managed_dropin_supported"`
		// ZaslonManaged is the Zaslon config file of an administrator, next
		// to the managed settings files.
		ZaslonManaged    string `yaml:"zaslon_managed"`
		BackupInfix      string `yaml:"backup_infix"`
		BackupTimeLayout string `yaml:"backup_time_layout"`
		BackupAttempts   int    `yaml:"backup_attempts"`
	} `yaml:"files"`
	Modes struct {
		File        mode `yaml:"file"`
		Dir         mode `yaml:"dir"`
		ManagedFile mode `yaml:"managed_file"`
		ManagedDir  mode `yaml:"managed_dir"`
	} `yaml:"modes"`
	ManagedDirs map[string]string `yaml:"managed_dirs"`
	Hook        struct {
		Type                string   `yaml:"type"`
		CommandWord         string   `yaml:"command_word"`
		OnFailureBlock      string   `yaml:"on_failure_block"`
		DefaultTimeoutSecs  int      `yaml:"default_timeout_seconds"`
		MinOnFailureVersion string   `yaml:"min_on_failure_version"`
		BinaryNames         []string `yaml:"binary_names"`
		// Popup describes the permission popup hook, which the person registers
		// by hand: its host event and the words after the binary.
		Popup struct {
			Event string   `yaml:"event"`
			Words []string `yaml:"words"`
		} `yaml:"popup"`
		// ExecFormGOOS lists the platforms where the hook is written in exec
		// form (command and args, no shell), because the host picks the shell
		// there (Git Bash or PowerShell) and no quoting suits both.
		ExecFormGOOS []string `yaml:"exec_form_goos"`
		Events       []Event  `yaml:"events"`
		Matcher      struct {
			Value string `yaml:"value"`
		} `yaml:"matcher"`
	} `yaml:"hook"`
	// ModelessGOOS lists the platforms whose file modes are synthetic: the
	// permission bits say nothing about who can write or execute, access
	// control lists decide. Mode checks are skipped there and a file counts as
	// executable when its extension is in ExecutableExtensions.
	ModelessGOOS         []string `yaml:"modeless_goos"`
	ExecutableExtensions []string `yaml:"executable_extensions"`
	Diff                 struct {
		MaxCells     int `yaml:"max_cells"`
		ContextLines int `yaml:"context_lines"`
	} `yaml:"diff"`

	Posture PostureConfig `yaml:"posture"`

	texts *textcat.Catalog
}

// Defaults loads and validates the embedded configuration.
func Defaults() (Config, error) { return parseConfig(defaultsYAML, textsYAML) }

// MustDefaults is Defaults for the exported helpers that have no error to
// return. The embedded files are proven valid by a unit test, so a failure
// here is a broken build, not a runtime condition.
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
		return Config{}, fmt.Errorf("settings defaults: %w", err)
	}
	cat, err := textcat.Parse(texts, nil)
	if err != nil {
		return Config{}, fmt.Errorf("settings texts: %w", err)
	}
	c.texts = cat
	if err := c.validate(); err != nil {
		return Config{}, fmt.Errorf("settings defaults: %w", err)
	}
	return c, nil
}

// validate rejects values that would make the installer write something the
// host cannot read.
func (c *Config) validate() error {
	var errs []error
	for name, v := range map[string]string{
		"files.folder": c.Files.Folder, "files.settings": c.Files.Settings, "files.local": c.Files.Local,
		"files.managed": c.Files.Managed, "files.zaslon_managed": c.Files.ZaslonManaged, "files.managed_dropin_dir": c.Files.ManagedDropinDir,
		"files.managed_dropin_file": c.Files.ManagedDropinFile, "files.backup_infix": c.Files.BackupInfix,
		"files.backup_time_layout": c.Files.BackupTimeLayout, "hook.type": c.Hook.Type,
		"hook.command_word": c.Hook.CommandWord, "hook.on_failure_block": c.Hook.OnFailureBlock,
		"hook.matcher.value": c.Hook.Matcher.Value, "hook.popup.event": c.Hook.Popup.Event,
	} {
		if v == "" {
			errs = append(errs, fmt.Errorf("%s is empty", name))
		}
	}
	if c.Files.ManagedDropinSupported && !strings.HasSuffix(c.Files.ManagedDropinFile, c.Files.DropinSuffix) {
		errs = append(errs, errors.New("files.managed_dropin_file must end in files.dropin_suffix, the host ignores other files"))
	}
	errs = append(errs, c.validateNumbers()...)
	errs = append(errs, c.validateLists()...)
	errs = append(errs, c.Posture.validate()...)
	return errors.Join(errs...)
}

func (c *Config) validateNumbers() []error {
	var errs []error
	if c.Hook.DefaultTimeoutSecs <= 0 {
		errs = append(errs, errors.New("hook.default_timeout_seconds must be positive"))
	}
	if len(c.Hook.Popup.Words) == 0 {
		errs = append(errs, errors.New("hook.popup.words must not be empty"))
	}
	if c.Files.BackupAttempts <= 0 || c.Diff.MaxCells <= 0 || c.Diff.ContextLines < 0 {
		errs = append(errs, errors.New("files.backup_attempts, diff.max_cells and diff.context_lines must be positive"))
	}
	if _, ok := parseVersion(c.Hook.MinOnFailureVersion); !ok {
		errs = append(errs, fmt.Errorf("hook.min_on_failure_version %q is not x.y.z", c.Hook.MinOnFailureVersion))
	}
	return errs
}

func (c *Config) validateLists() []error {
	var errs []error
	if len(c.Hook.BinaryNames) == 0 || len(c.ManagedDirs) == 0 || len(c.Hook.Events) == 0 {
		errs = append(errs, errors.New("hook.binary_names, hook.events and managed_dirs must not be empty"))
	}
	return append(errs, c.validateEvents()...)
}

func (c *Config) validateEvents() []error {
	var errs []error
	seen := map[string]bool{}
	for _, e := range c.Hook.Events {
		if e.Arg == "" || e.Event == "" || seen[e.Arg] {
			errs = append(errs, fmt.Errorf("hook.events: %q is empty or repeated", e.Arg))
		}
		seen[e.Arg] = true
	}
	for goos, dir := range c.ManagedDirs {
		if dir == "" {
			errs = append(errs, fmt.Errorf("managed_dirs.%s is empty", goos))
		}
	}
	return errs
}

// parseVersion reads x.y.z, nothing more.
func parseVersion(s string) ([3]int, bool) {
	var v [3]int
	parts := strings.Split(s, ".")
	if len(parts) != len(v) {
		return v, false
	}
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			return v, false
		}
		v[i] = n
	}
	return v, true
}

// Matcher returns the tool matcher both hooks use.
func (c *Config) Matcher() string { return c.Hook.Matcher.Value }

// MinOnFailureVersion is the first Claude Code version with onFailure.
func (c *Config) MinOnFailureVersion() string { return c.Hook.MinOnFailureVersion }

// DefaultTimeout is the host side timeout of the hook, in seconds.
func (c *Config) DefaultTimeout() int { return c.Hook.DefaultTimeoutSecs }

// IsObserver reports whether the host event is one of the observer events.
func (c *Config) IsObserver(event string) bool {
	for _, e := range c.Hook.Events {
		if e.Event == event {
			return e.Observer
		}
	}
	return false
}

// EventFor maps a hook subcommand to its host event, empty if unknown.
func (c *Config) EventFor(arg string) string {
	for _, e := range c.Hook.Events {
		if e.Arg == arg {
			return e.Event
		}
	}
	return ""
}

// Text renders a text of the package catalogue.
func (c *Config) Text(id string, kv ...string) string { return c.texts.Text(id, kv...) }

// errorf renders a text and wraps cause.
func (c *Config) errorf(id string, cause error, kv ...string) error {
	return c.texts.Errorf(id, cause, kv...)
}

// UserFile returns the user settings path. configDir is the value of
// CLAUDE_CONFIG_DIR, which relocates the whole .claude folder, and may be
// empty.
func (c *Config) UserFile(home, configDir string) string {
	if configDir != "" {
		return filepath.Join(configDir, c.Files.Settings)
	}
	return filepath.Join(home, c.Files.Folder, c.Files.Settings)
}

// ProjectFile returns the shared project settings path.
func (c *Config) ProjectFile(projectDir string) string {
	return filepath.Join(projectDir, c.Files.Folder, c.Files.Settings)
}

// LocalFile returns the project-local settings path.
func (c *Config) LocalFile(projectDir string) string {
	return filepath.Join(projectDir, c.Files.Folder, c.Files.Local)
}

// ManagedDir returns the system directory of managed settings files for a
// GOOS value. The empty string means the platform has no documented path.
func (c *Config) ManagedDir(goos string) string { return c.ManagedDirs[goos] }

// ManagedConfigFile returns the path of the managed Zaslon config file for a
// GOOS value, or the empty string for a platform without a managed directory.
func (c *Config) ManagedConfigFile(goos string) string {
	dir := c.ManagedDir(goos)
	if dir == "" {
		return ""
	}
	return filepath.Join(dir, c.Files.ZaslonManaged)
}

// ManagedTarget returns the file Zaslon writes for the managed scope: its own
// drop-in file when the host reads the drop-in directory, otherwise the
// managed settings file. ok is false for a platform without a known directory.
func (c *Config) ManagedTarget(goos string) (path string, ok bool) {
	dir := c.ManagedDir(goos)
	if dir == "" {
		return "", false
	}
	if c.Files.ManagedDropinSupported {
		return filepath.Join(dir, c.Files.ManagedDropinDir, c.Files.ManagedDropinFile), true
	}
	return filepath.Join(dir, c.Files.Managed), true
}
