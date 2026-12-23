// Package config holds every tunable of Zaslon as typed values.
//
// Values come from five layers. In increasing precedence: the embedded
// defaults.yml, the user's config.yml, ZASLON_* environment variables, command
// line flags and the managed file of an administrator. The hook reads no
// environment variable, see internal/cli. Every layer is validated per key, and an error always
// names the key. The package never reads the process environment or the real
// file system itself: both are injected, so tests run with fakes.
//
// Nothing tunable is a constant in code. The only constants left are limits
// that protect the guard itself, such as the size of the config file.
package config

import (
	"time"

	"github.com/lukassto/zaslon/internal/migrate"
)

// FormatVersion is the version of the config.yml format this build reads and
// writes. Raising it needs a step in internal/migrate and a fixture in
// tests/upgrade. Version 0 is a file written before the field existed.
const FormatVersion = 1

// Format describes config.yml for internal/migrate.
func Format() migrate.Format {
	return migrate.Format{Name: "config", Key: versionKey, Oldest: 0, Current: FormatVersion, Steps: migrate.ConfigSteps()}
}

// versionKey is the top-level field that carries the format version.
const versionKey = "version"

// lockKey is the top-level field of the managed file that locks the monitor
// settings.
const lockKey = "lock"

// authKey is the top-level section of the managed file that makes the possession
// factor mandatory. Like lock it is read from the managed file only.
const authKey = "auth"

// authRequiredKey is the one field of the auth section.
const authRequiredKey = "required"

// authConfig is the managed-only auth section.
type authConfig struct {
	// Required makes the possession factor mandatory for every weakening
	// command and forbids `zaslon auth disable`.
	Required bool `yaml:"required"`
}

// presenceKey is the top-level section of the managed file that sets the proof
// of human presence. Like lock and auth it is read from the managed file only:
// a user file can be written by a script the agent runs, so it must not be able
// to switch the proof off.
const presenceKey = "presence"

// presenceConfig is the managed-only presence section. A field that is not set
// keeps the default of internal/presence.
type presenceConfig struct {
	// Required is false only where an administrator turned the proof off.
	Required *bool `yaml:"required"`
	// TerminalStrength and UIStrength raise the weakest provider that counts
	// for a command typed on a terminal and for an approval client. Only
	// "weak" and "strong" are valid.
	// Grace is the longest time a proof stays good, a duration such as 2m, and
	// 0 turns the grace window off. Empty leaves the default. The embedded
	// maximum caps it.
	Grace            string `yaml:"grace"`
	TerminalStrength string `yaml:"terminal_strength"`
	UIStrength       string `yaml:"ui_strength"`
}

// Config is the complete set of settings. The yaml tags are the key names
// that users see, with the nesting joined by dots (hook.timeout).
type Config struct {
	// Version is the format version of the file. It is not a setting: it has no
	// key, no environment variable and no command line flag.
	Version int `yaml:"version" key:"-"`
	// Lock is read from the managed file only, it is not a setting: it has no
	// key, no environment variable and no flag. A locked process ignores the
	// monitor settings of every layer below the managed file.
	Lock bool `yaml:"lock" key:"-"`
	// Auth is read from the managed file only, like Lock: it has no key,
	// no environment variable and no flag.
	Auth authConfig `yaml:"auth" key:"-"`
	// Presence is read from the managed file only, like Auth.
	Presence presenceConfig `yaml:"presence" key:"-"`
	Preset   string         `yaml:"preset"`
	// Mode is "enforce" or "monitor". In monitor mode the guard evaluates and
	// audits every call but the hook answers allow, see internal/app.
	Mode string `yaml:"mode"`
	// MonitorRules lists rule ids or packs ("git.*") that are observed only.
	MonitorRules []string         `yaml:"monitor_rules"`
	Policy       policyConfig     `yaml:"policy"`
	Shell        shellConfig      `yaml:"shell"`
	Hook         hookConfig       `yaml:"hook"`
	Host         hostConfig       `yaml:"host"`
	State        stateConfig      `yaml:"state"`
	Audit        auditConfig      `yaml:"audit"`
	Notify       notifyConfig     `yaml:"notify"`
	Update       updateConfig     `yaml:"update"`
	Doctor       doctorConfig     `yaml:"doctor"`
	Agent        agentConfig      `yaml:"agent"`
	Scan         scanConfig       `yaml:"scan"`
	Blast        blastConfig      `yaml:"blast"`
	Redirect     redirectConfig   `yaml:"redirect"`
	Grant        grantConfig      `yaml:"grant"`
	Provenance   provenanceConfig `yaml:"provenance"`
	Taint        taintConfig      `yaml:"taint"`
	Ask          askConfig        `yaml:"ask"`
	MCP          mcpConfig        `yaml:"mcp"`
}

// taintConfig tunes the taint of a session, see docs/explanation/untrusted-content.md.
type taintConfig struct {
	// TrustedHosts are the person's own servers: host names, *.domain
	// wildcards, IP addresses or CIDR networks. A fetch whose URLs all point at
	// them brings no foreign content into the session, so it taints nothing.
	// The internal/taint package checks the patterns.
	TrustedHosts []string `yaml:"trusted_hosts"`
	// DeniedPathWindow is how long after a denied call an edit, write or read
	// of a path that call touched asks instead of passing, as a duration such
	// as 30m. It closes the way around a denial through another tool, see
	// docs/explanation/untrusted-content.md.
	DeniedPathWindow string `yaml:"denied_path_window"`
	// HeldCallWindow is how long a call that taint held back can be released
	// by the owner with `zaslon taint release`, as a duration such as 1h.
	HeldCallWindow string `yaml:"held_call_window"`
	// ReleaseWindow is how long a release by the owner waits for the one call
	// it names, as a duration such as 5m. The call that uses it up, or the end
	// of the window, ends it.
	ReleaseWindow string `yaml:"release_window"`
	// Decay is how long a session must stay without new untrusted content
	// before its taint drops, as a duration such as 30m. 0 keeps the taint for
	// the whole session. Sources that must not decay are listed in
	// internal/taint/data/taint.yaml.
	Decay string `yaml:"decay"`
	// OwnWrittenFiles lets the session read a file outside the project without
	// the semi taint of that read when the session itself wrote the whole file
	// with the Write tool and the file is unchanged since. Off by default: it
	// loosens the guard, see docs/explanation/untrusted-content.md.
	OwnWrittenFiles bool `yaml:"own_written_files"`
}

// askConfig tunes what the owner is told about asks that repeat.
type askConfig struct {
	// RepeatNoticeAfter is how many times the same rule must have asked in one
	// session before the next ask says how often it has asked. 0 switches the
	// notice off. It only adds words to the reason: no verdict changes.
	RepeatNoticeAfter int `yaml:"repeat_notice_after"`
}

// mcpConfig holds the switches of the MCP servers that Zaslon itself offers,
// see docs/reference/mcp.md.
type mcpConfig struct {
	Analyst analystConfig `yaml:"analyst"`
}

// analystConfig switches the read-only analyst server of `zaslon mcp analyst`.
type analystConfig struct {
	// Enabled lets `zaslon mcp analyst` start. It is off by default, so a
	// server that exposes the audit data to an agent host is always a choice.
	Enabled bool `yaml:"enabled"`
}

// provenanceConfig tunes value provenance, see docs/explanation/untrusted-content.md.
type provenanceConfig struct {
	// ResearchFetch lets a WebFetch of a URL that the session's own WebSearch
	// returned pass once per origin. Off, every such fetch of a new value asks.
	ResearchFetch bool `yaml:"research_fetch"`
}

// grantConfig holds the owner's switches of grants, see docs/reference/cli.md.
type grantConfig struct {
	// CommandsEnabled lets `zaslon grant add --command` create grants that
	// lower an ask about a shell command, and lets the hook honour them. It is
	// off by default and only the owner sets it: `zaslon config` refuses inside
	// an agent session. While it is off, command grants in the file are ignored.
	CommandsEnabled bool `yaml:"commands_enabled"`
}

// redirectConfig tunes the redirect verdict: a risky command is rewritten into
// its reversible form instead of asking.
type redirectConfig struct {
	Enabled bool `yaml:"enabled"`
	// Rules lists the rule ids or packs ("git.*") whose redirect applies.
	Rules []string `yaml:"rules"`
	// AutoRun answers allow for a rewritten ask, so the command runs without a
	// prompt. Off, the host shows the rewritten command and asks.
	AutoRun bool `yaml:"auto_run"`
	// TrashDir is the directory below the project root that receives moved files.
	TrashDir string `yaml:"trash_dir"`
}

// policyConfig locates the policy files.
type policyConfig struct {
	UserFile    string `yaml:"user_file"`
	ProjectFile string `yaml:"project_file"`
	// Dirs lists directories whose *.yml files are user policy files.
	Dirs []string `yaml:"dirs"`
	// Ancestors turns on the lookup of the project policy file in the parent
	// directories of the project, up to AncestorCeiling.
	Ancestors bool `yaml:"ancestors"`
	// AncestorCeiling is the highest directory of that lookup. Empty means the
	// home directory.
	AncestorCeiling string `yaml:"ancestor_ceiling"`
	// TrustedTrees lists directories whose policy file counts as a user file,
	// once it is pinned.
	TrustedTrees []string `yaml:"trusted_trees"`
}

// shellConfig locates the user's table of extra command wrappers.
type shellConfig struct {
	// WrappersFile is an absolute path. Empty means wrappers.yml next to
	// config.yml, and a missing default file means no extra wrappers.
	WrappersFile string `yaml:"wrappers_file"`
}

// hookConfig tunes the hook command.
type hookConfig struct {
	Timeout       string `yaml:"timeout"`
	MaxInputBytes int    `yaml:"max_input_bytes"`
	EmitAllow     bool   `yaml:"emit_allow"`
	// CommandView is how an ask shows the command: summary, full or off.
	CommandView string `yaml:"command_view"`
	// SummaryMaxChars is the length the summary aims for.
	SummaryMaxChars int `yaml:"summary_max_chars"`
}

// hostConfig tunes what the installer writes into the host settings.
type hostConfig struct {
	Matcher        string `yaml:"matcher"`
	TimeoutSeconds int    `yaml:"timeout_seconds"`
	OnFailureBlock bool   `yaml:"on_failure_block"`
}

// stateConfig locates the trust state.
type stateConfig struct {
	Dir string `yaml:"dir"`
}

// auditConfig tunes the audit log and the state retention.
type auditConfig struct {
	Enabled       bool   `yaml:"enabled"`
	File          string `yaml:"file"`
	RetentionDays int    `yaml:"retention_days"`
}

// notifyConfig tunes how a human is told about an ask, a deny or a redaction.
type notifyConfig struct {
	// On lists the events that notify: ask, deny and redaction.
	On      []string `yaml:"on"`
	Bell    bool     `yaml:"bell"`
	Command string   `yaml:"command"`
	Timeout string   `yaml:"timeout"`
}

// updateConfig tunes the optional version check of doctor.
type updateConfig struct {
	Check   bool   `yaml:"check"`
	URL     string `yaml:"url"`
	Timeout string `yaml:"timeout"`
}

// doctorConfig tunes the checks of `zaslon doctor`.
type doctorConfig struct {
	MinClaudeVersion string   `yaml:"min_claude_version"`
	VersionTimeout   string   `yaml:"version_timeout"`
	ClaudeCommand    string   `yaml:"claude_command"`
	RequiredTools    []string `yaml:"required_tools"`
}

// agentConfig tells how an agent session is recognised.
type agentConfig struct {
	EnvVars []string `yaml:"env_vars"`
}

// scanConfig tunes `zaslon scan-text`.
type scanConfig struct {
	MaxBytes int `yaml:"max_bytes"`
}

// blastConfig tunes the blast radius line of an ask or deny: a count of what
// the call would touch. The measurement stops at these bounds and then drops
// the line, so it never delays the verdict by more than the budget.
type blastConfig struct {
	Enabled     bool   `yaml:"enabled"`
	Budget      string `yaml:"budget"`
	MaxEntries  int    `yaml:"max_entries"`
	MaxDepth    int    `yaml:"max_depth"`
	MaxGitBytes int    `yaml:"max_git_bytes"`
	GitCap      int    `yaml:"git_cap"`
}

// DeniedPathWindow returns taint.denied_path_window. It is valid after a
// successful load.
func (c Config) DeniedPathWindow() time.Duration { return mustDuration(c.Taint.DeniedPathWindow) }

// HeldCallWindow returns taint.held_call_window. It is valid after a successful load.
func (c Config) HeldCallWindow() time.Duration { return mustDuration(c.Taint.HeldCallWindow) }

// ReleaseWindow returns taint.release_window. It is valid after a successful load.
func (c Config) ReleaseWindow() time.Duration { return mustDuration(c.Taint.ReleaseWindow) }

// TaintDecay returns taint.decay, where 0 means a taint never decays. It is
// valid after a successful load, and an unreadable value counts as 0.
func (c Config) TaintDecay() time.Duration { return mustDuration(c.Taint.Decay) }

// BlastBudget returns blast.budget. It is valid after a successful load.
func (c Config) BlastBudget() time.Duration { return mustDuration(c.Blast.Budget) }

// HookTimeout returns hook.timeout. It is valid after a successful load.
func (c Config) HookTimeout() time.Duration { return mustDuration(c.Hook.Timeout) }

// NotifyTimeout returns notify.timeout. It is valid after a successful load.
func (c Config) NotifyTimeout() time.Duration { return mustDuration(c.Notify.Timeout) }

// UpdateTimeout returns update.timeout. It is valid after a successful load.
func (c Config) UpdateTimeout() time.Duration { return mustDuration(c.Update.Timeout) }

// VersionTimeout returns doctor.version_timeout. It is valid after a successful load.
func (c Config) VersionTimeout() time.Duration { return mustDuration(c.Doctor.VersionTimeout) }

// mustDuration parses a duration that validation already accepted. A value
// that was not validated yields zero, which every caller treats as "use the
// strictest bound", never as unlimited.
func mustDuration(s string) time.Duration {
	d, err := time.ParseDuration(s)
	if err != nil {
		return 0
	}
	return d
}

// Origin says which layer a value comes from.
type Origin string

// Origins, from lowest to highest precedence.
const (
	OriginDefault Origin = "default"
	OriginFile    Origin = "file"
	OriginEnv     Origin = "env"
	OriginFlag    Origin = "flag"
	// OriginManaged is the managed file, which outranks every other layer.
	OriginManaged Origin = "managed"
)

// Resolved is a loaded configuration with the origin of every key.
type Resolved struct {
	Config  Config
	Origins map[string]Origin
	// Path is the user config file that was consulted, whether or not it exists.
	Path string
	// FileExists is true when the file was found and read.
	FileExists bool
	// ManagedPath is the managed file that was consulted, whether or not it
	// exists. ManagedExists is true when it was found and read.
	ManagedPath   string
	ManagedExists bool
}

// Locked reports whether the managed file locked the monitor settings.
func (r Resolved) Locked() bool { return r.ManagedExists && r.Config.Lock }

// Row is one line of `zaslon config list`.
type Row struct {
	Key    string
	Value  string
	Origin Origin
}

// Problem codes of a KeyError. The message catalog has one entry per code
// under "config.err.<code>", so this package carries no prose.
const (
	CodeUnknownKey = "unknown_key"
	CodeWrongType  = "wrong_type"
	CodeBadBool    = "bad_bool"
	CodeBadInt     = "bad_int"
	CodeBadValue   = "bad_value"
	CodeOutOfRange = "out_of_range"
	CodeNotAbs     = "not_absolute"
	CodeBadURL     = "bad_url"
	CodeBadRegexp  = "bad_regexp"
	CodeEmptyList  = "empty_list"
	CodeBadName    = "bad_name"
	CodeBadFile    = "bad_file"
)

// KeyError is a validation failure that names the key it is about. Value is
// the offending input and Want describes what is accepted. Both are data for
// the message template, never part of Error, which stays machine readable.
type KeyError struct {
	Key   string
	Code  string
	Value string
	Want  string
}

// Error implements error.
func (e *KeyError) Error() string {
	return "config key \"" + e.Key + "\": " + e.Code
}
