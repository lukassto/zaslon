package taint

import (
	"io/fs"
	"time"
)

// Config is the typed form of data/taint.yaml. Callers may start from
// [DefaultConfig], change fields and pass it to [New].
type Config struct {
	Limits struct {
		MaxSources  int   `yaml:"max_sources"`
		MaxKind     int   `yaml:"max_kind"`
		MaxRef      int   `yaml:"max_ref"`
		MaxFileSize int64 `yaml:"max_file_bytes"`
		// MaxSidecar is the most a sidecar file may hold.
		MaxSidecar int64 `yaml:"max_sidecar_bytes"`
		// MaxTrustedUse is the most the record of trusted host use may hold.
		MaxTrustedUse int64 `yaml:"max_trusted_use_bytes"`
		// TrustedUseGap is how long a recorded use stays unchanged.
		TrustedUseGap time.Duration `yaml:"trusted_use_gap"`
		// LastMarkGap is how long a repeated mark of a known source leaves the
		// stored time of the last mark unchanged, so a loop of fetches costs a
		// write a minute, not one per call.
		LastMarkGap time.Duration `yaml:"last_mark_gap"`
	} `yaml:"limits"`
	Decay struct {
		// After is how long a session must stay quiet before its taint drops.
		// It is not in the data file: it is the user's taint.decay, given to
		// [Open] with [WithDecay]. Zero means a taint never decays.
		After time.Duration `yaml:"-"`
		// NeverKinds are source kinds whose taint never decays. One mark of
		// such a kind pins the session until a person clears it.
		NeverKinds []string `yaml:"never_kinds"`
	} `yaml:"decay"`
	// List holds what `zaslon taint list` and `taint clear` use to help a
	// person find a session.
	List struct {
		// RecentWindow is how long ago a session may have been marked to count
		// as recent. The list shows only recent sessions unless asked for all.
		RecentWindow time.Duration `yaml:"recent_window"`
		// BlockedWindow is how long a block of a call stays flagged.
		BlockedWindow time.Duration `yaml:"blocked_window"`
		// SecretKind is the source kind of a secret that this session read.
		SecretKind string `yaml:"secret_kind"`
		// MinPrefix is the shortest id prefix a person may type to name a
		// session. The list shows more than this, so a prefix of the list is enough.
		MinPrefix int `yaml:"min_prefix"`
	} `yaml:"list"`
	Files struct {
		LockName      string `yaml:"lock_name"`
		TmpPrefix     string `yaml:"tmp_prefix"`
		SessionSuffix string `yaml:"session_suffix"`
		// TrustedUseName is the file in the state directory that holds when
		// each trusted host pattern last let a fetch pass untainted.
		TrustedUseName string `yaml:"trusted_use_name"`
		// SidecarSuffixes name the extra per-session files other packages keep
		// next to the state file. Prune and Clear treat them as part of the session.
		SidecarSuffixes []string    `yaml:"sidecar_suffixes"`
		DirMode         fs.FileMode `yaml:"dir_mode"`
		LockMode        fs.FileMode `yaml:"lock_mode"`
	} `yaml:"files"`
	Locks struct {
		Wait         time.Duration `yaml:"wait"`
		BackoffStart time.Duration `yaml:"backoff_start"`
		BackoffMax   time.Duration `yaml:"backoff_max"`
		StaleAfter   time.Duration `yaml:"stale_after"`
		Poll         time.Duration `yaml:"poll"`
	} `yaml:"locks"`
	Paths struct {
		OverrideEnv    string   `yaml:"override_env"`
		XDGEnv         string   `yaml:"xdg_env"`
		XDGDir         string   `yaml:"xdg_dir"`
		WindowsEnv     string   `yaml:"windows_env"`
		WindowsDir     []string `yaml:"windows_dir"`
		HomeEnv        string   `yaml:"home_env"`
		HomeEnvWindows string   `yaml:"home_env_windows"`
		DarwinDir      []string `yaml:"darwin_dir"`
		DefaultDir     []string `yaml:"default_dir"`
	} `yaml:"paths"`
	Classify struct {
		Tools []ToolRule `yaml:"tools"`
		Read  struct {
			Kind string `yaml:"kind"`
			Ref  string `yaml:"ref"`
			Tier string `yaml:"tier"`
		} `yaml:"read"`
		Bash BashConfig `yaml:"bash"`
	} `yaml:"classify"`
}

// BashConfig classifies the simple commands of a shell command line.
type BashConfig struct {
	// LocalHosts are hosts that name the machine itself.
	LocalHosts []string `yaml:"local_hosts"`
	// LocalTier is the tier of a rule without RemoteURL whose URL arguments all
	// point at LocalHosts.
	LocalTier string     `yaml:"local_tier"`
	Rules     []BashRule `yaml:"rules"`
}

// BashRule marks the output of a command as outside content.
type BashRule struct {
	Kind string `yaml:"kind"`
	Tier string `yaml:"tier"`
	// Ref is "host" or "command", see data/taint.yaml.
	Ref      string   `yaml:"ref"`
	Commands []string `yaml:"commands"`
	// Words are arguments that must appear in order among those without a leading dash.
	Words []string `yaml:"words"`
	// RemoteURL requires a URL argument with a non-local host.
	RemoteURL bool `yaml:"remote_url"`
}

// ToolRule classifies host tools by exact name or by name prefix.
type ToolRule struct {
	Kind   string   `yaml:"kind"`
	Tier   string   `yaml:"tier"`
	Names  []string `yaml:"names"`
	Prefix string   `yaml:"prefix"`
}
