package update

import "time"

// VersionCheck configures how the new binary reports its version.
type VersionCheck struct {
	Args []string `yaml:"args"`
}

// Install configures backup, lock and replacement.
// Install configures backup, lock and replacement.
type Install struct {
	BackupSuffix    string        `yaml:"backup_suffix"`
	LockSuffix      string        `yaml:"lock_suffix"`
	LockStale       time.Duration `yaml:"lock_stale"`
	StagePattern    string        `yaml:"stage_pattern"`
	RenameAsideGOOS []string      `yaml:"rename_aside_goos"`
}

// Confirm configures the confirmation prompt.
// Confirm configures the confirmation prompt.
type Confirm struct {
	YesAnswers []string `yaml:"yes_answers"`
}
