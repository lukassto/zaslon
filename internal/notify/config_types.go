package notify

import (
	"io/fs"
	"time"
)

// FilesConfig names the files and sets their modes.
type FilesConfig struct {
	Settings string      `yaml:"settings"`
	Dir      string      `yaml:"dir"`
	Outbox   string      `yaml:"outbox"`
	State    string      `yaml:"state"`
	Lock     string      `yaml:"lock"`
	FileMode fs.FileMode `yaml:"file_mode"`
	DirMode  fs.FileMode `yaml:"dir_mode"`
}

// LimitsConfig bounds sizes and counts.
type LimitsConfig struct {
	OutboxFiles  int            `yaml:"outbox_files"`
	EventBytes   int64          `yaml:"event_bytes"`
	SettingsSize int64          `yaml:"settings_bytes"`
	StateBytes   int64          `yaml:"state_bytes"`
	StateEntries int            `yaml:"state_entries"`
	SecretBytes  int64          `yaml:"secret_bytes"`
	FieldRunes   map[string]int `yaml:"field_runes"`
}

// RetryConfig bounds how long and how often a send is tried.
type RetryConfig struct {
	MaxAge      time.Duration `yaml:"max_age"`
	MaxAttempts int           `yaml:"max_attempts"`
	LockStale   time.Duration `yaml:"lock_stale"`
}

// DefaultsConfig holds the values notify.yml may leave out.
type DefaultsConfig struct {
	Timeout      time.Duration `yaml:"timeout"`
	DedupeWindow time.Duration `yaml:"dedupe_window"`
	RateMax      int           `yaml:"rate_max"`
	RatePer      time.Duration `yaml:"rate_per"`
	Lead         time.Duration `yaml:"lead"`
}

// BoundsConfig holds the allowed ranges of the settings.
type BoundsConfig struct {
	Timeout DurationRange `yaml:"timeout"`
	Lead    DurationRange `yaml:"lead"`
	// MinWait bounds the minimum wait of an ask. Zero is allowed and means none.
	MinWait DurationRange `yaml:"min_wait"`
	RateMax IntRange      `yaml:"rate_max"`
}

// CredentialsConf says where credentials are read from.
type CredentialsConf struct {
	KeychainService string `yaml:"keychain_service"`
	SecurityTool    string `yaml:"security_tool"`
	SecretTool      string `yaml:"secret_tool"`
	NameMaxRunes    int    `yaml:"name_max_runes"`
}
