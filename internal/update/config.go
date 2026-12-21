package update

import "time"

// Config holds every tunable of the update command. The embedded defaults.yml
// fills it, the composition root may change fields before it builds a Command.
// Nothing in this package falls back to a value that is not in Config.
type Config struct {
	Repository   string       `yaml:"repository"`
	APIBaseURL   string       `yaml:"api_base_url"`
	LatestPath   string       `yaml:"latest_path"`
	TagPath      string       `yaml:"tag_path"`
	Accept       string       `yaml:"accept"`
	APIVersion   string       `yaml:"api_version"`
	UserAgent    string       `yaml:"user_agent"`
	TokenEnv     string       `yaml:"token_env"`
	AllowedHosts []string     `yaml:"allowed_hosts"`
	RefuseEnv    []string     `yaml:"refuse_env"`
	Limits       Limits       `yaml:"limits"`
	Timeouts     Timeouts     `yaml:"timeouts"`
	Assets       Assets       `yaml:"assets"`
	Platforms    []string     `yaml:"platforms"`
	Signature    Signature    `yaml:"signature"`
	Attestation  Attestation  `yaml:"attestation"`
	VersionCheck VersionCheck `yaml:"version_check"`
	Install      Install      `yaml:"install"`
	Confirm      Confirm      `yaml:"confirm"`
	PostInstall  PostInstall  `yaml:"post_install"`
	Notes        Notes        `yaml:"notes"`
}

// Limits are size and count caps. Every response and every read is bounded.
type Limits struct {
	APIBytes           int64 `yaml:"api_bytes"`
	ChecksumsBytes     int64 `yaml:"checksums_bytes"`
	ArchiveBytes       int64 `yaml:"archive_bytes"`
	RulesBytes         int64 `yaml:"rules_bytes"`
	BinaryBytes        int64 `yaml:"binary_bytes"`
	ArchiveEntries     int   `yaml:"archive_entries"`
	NotesBytes         int   `yaml:"notes_bytes"`
	CommandOutputBytes int64 `yaml:"command_output_bytes"`
	MaxRedirects       int   `yaml:"max_redirects"`
}

// Timeouts bound every external operation.
type Timeouts struct {
	Request      time.Duration `yaml:"request"`
	Download     time.Duration `yaml:"download"`
	Signature    time.Duration `yaml:"signature"`
	Attestation  time.Duration `yaml:"attestation"`
	VersionCheck time.Duration `yaml:"version_check"`
}

// Assets describes how release assets are named.
type Assets struct {
	Project        string            `yaml:"project"`
	ArchiveName    string            `yaml:"archive_name"`
	ArchiveFormats map[string]string `yaml:"archive_formats"`
	ChecksumsName  string            `yaml:"checksums_name"`
	RulesName      string            `yaml:"rules_name"`
	BinaryName     string            `yaml:"binary_name"`
	BinarySuffix   map[string]string `yaml:"binary_suffix"`
	TagPrefix      string            `yaml:"tag_prefix"`
}

// Signature configures the cosign verification of checksums.txt.
type Signature struct {
	Command string   `yaml:"command"`
	Args    []string `yaml:"args"`
	// VersionArgs make the command print its version, MinMajor is the oldest
	// accepted major version.
	VersionArgs []string `yaml:"version_args"`
	MinMajor    int      `yaml:"min_major"`
	// Identity and Issuer pin the signer. Identity may use {repository}.
	Identity string `yaml:"identity"`
	Issuer   string `yaml:"issuer"`
	// BundleSuffix is appended to the checksums file name.
	BundleSuffix string `yaml:"bundle_suffix"`
}

// Attestation configures the gh based verification of the archive.
type Attestation struct {
	Command string   `yaml:"command"`
	Args    []string `yaml:"args"`
	// AuthArgs make gh report whether it is logged in. A failing run means the
	// attestation is not checked, it does not fail the update.
	AuthArgs []string `yaml:"auth_args"`
}
