package uiapp

import (
	"bytes"
	_ "embed"
	"errors"
	"fmt"
	"io/fs"

	"go.yaml.in/yaml/v3"
)

//go:embed data/uiapp.yaml
var configYAML []byte

// Config is data/uiapp.yaml.
type Config struct {
	Version int `yaml:"version"`
	Needs   struct {
		DefaultSnoozeHours int    `yaml:"default_snooze_hours"`
		MaxSnoozeHours     int    `yaml:"max_snooze_hours"`
		ExpiringHours      int    `yaml:"expiring_hours"`
		TaintDays          int    `yaml:"taint_days"`
		TaintMax           int    `yaml:"taint_max"`
		TitleMax           int    `yaml:"title_max"`
		MaxItems           int    `yaml:"max_items"`
		StateFile          string `yaml:"state_file"`
	} `yaml:"needs"`
	// Latency is how the hook latency is measured when the diagnostic log has no
	// hook_ms samples: a few runs of `zaslon doctor --timing`, kept for a while.
	Latency struct {
		ProbeRuns    int `yaml:"probe_runs"`
		CacheSeconds int `yaml:"cache_seconds"`
	} `yaml:"latency"`
	Approvals struct {
		HistoryMax int `yaml:"history_max"`
	} `yaml:"approvals"`
	Rules struct {
		HitDays int `yaml:"hit_days"`
	} `yaml:"rules"`
	Trusted struct {
		ConfigFile string `yaml:"config_file"`
		MetaFile   string `yaml:"meta_file"`
		NoteMax    int    `yaml:"note_max"`
		MaxItems   int    `yaml:"max_items"`
	} `yaml:"trusted"`
	Release struct {
		ConfirmWord string `yaml:"confirm_word"`
	} `yaml:"release"`
	SettingsFile       string `yaml:"settings_file"`
	ThemeFile          string `yaml:"theme_file"`
	PolicyBackupSuffix string `yaml:"policy_backup_suffix"`
	// PolicyHistoryMax is how many kept versions of the policy file stay. Each
	// save adds one, so without a cap the folder grows with every click.
	PolicyHistoryMax int         `yaml:"policy_history_max"`
	PolicyFileMode   fs.FileMode `yaml:"policy_file_mode"`
	Run              struct {
		TimeoutSeconds    int    `yaml:"timeout_seconds"`
		ReplayDefaultDays int    `yaml:"replay_default_days"`
		ReplayMaxDays     int    `yaml:"replay_max_days"`
		ExamplesMax       int    `yaml:"examples_max"`
		GraceFD           int    `yaml:"grace_fd"`
		TmpPattern        string `yaml:"tmp_pattern"`
		TmpPolicyName     string `yaml:"tmp_policy_name"`
		DefaultTaint      string `yaml:"default_taint"`
		PresenceGraceFile string `yaml:"presence_grace_file"`
	} `yaml:"run"`
	// Search is how the words of a question are read and widened.
	Search struct {
		// MinTermBytes is the shortest word that counts.
		MinTermBytes int `yaml:"min_term_bytes"`
		// WhyTerms is how many matched words a rule group names.
		WhyTerms int `yaml:"why_terms"`
		// Synonyms maps a word to the words that mean the same in a search.
		Synonyms map[string][]string `yaml:"synonyms"`
	} `yaml:"search"`
	// RuleDraft is how a rule is drafted for a recorded call.
	RuleDraft RuleDraftConfig `yaml:"rule_draft"`
	Live      struct {
		PollMs int `yaml:"poll_ms"`
		Buffer int `yaml:"buffer"`
	} `yaml:"live"`
	// Texts says which rendered English texts the dashboard may word again.
	Texts struct {
		Retranslate []string `yaml:"retranslate"`
	} `yaml:"texts"`
	Settings struct {
		IdleTimeoutMinutes int      `yaml:"idle_timeout_minutes"`
		DefaultRangeDays   int      `yaml:"default_range_days"`
		LogLevel           string   `yaml:"log_level"`
		Language           string   `yaml:"language"`
		Languages          []string `yaml:"languages"`
		Modes              []string `yaml:"modes"`
		Densities          []string `yaml:"densities"`
		Motions            []string `yaml:"motions"`
		MaxTokens          int      `yaml:"max_tokens"`
		MaxValueBytes      int      `yaml:"max_value_bytes"`
		AppNameMax         int      `yaml:"app_name_max"`
	} `yaml:"settings"`
}

// DefaultConfig decodes the embedded configuration.
func DefaultConfig() (Config, error) { return ParseConfig(configYAML) }

// ParseConfig decodes strictly and validates.
func ParseConfig(data []byte) (Config, error) {
	var c Config
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&c); err != nil {
		return Config{}, fmt.Errorf("uiapp: decode config: %w", err)
	}
	return c, c.Validate()
}

// Validate rejects a configuration that cannot work.
func (c Config) Validate() error {
	checks := []struct {
		bad bool
		msg string
	}{
		{c.filesBad(), "file names are missing"},
		{c.runBad(), "run limits are inconsistent"},
		{c.Live.PollMs < 50 || c.Live.Buffer < 1, "live feed settings are inconsistent"},
		{c.Approvals.HistoryMax < 1, "approval history size is missing"},
		{c.Rules.HitDays < 1, "rule hit window is missing"},
		{c.Search.MinTermBytes < 1 || c.Search.WhyTerms < 1, "search settings are incomplete"},
		{c.Latency.ProbeRuns < 1 || c.Latency.CacheSeconds < 0, "latency probe settings are inconsistent"},
		{c.Needs.DefaultSnoozeHours < 1 || c.Needs.MaxItems < 1 || c.Needs.TaintMax < 1 || c.Needs.TitleMax < 10, "needs settings are inconsistent"},
		{c.Trusted.ConfigFile == "" || c.Trusted.MetaFile == "" || c.Trusted.NoteMax < 1 || c.Trusted.MaxItems < 1 || c.Release.ConfirmWord == "", "trusted host or release settings are incomplete"},
		{c.themeBad(), "theme settings are incomplete"},
		{c.RuleDraft.bad(), "rule draft settings are incomplete"},
	}
	for _, ch := range checks {
		if ch.bad {
			return errors.New("uiapp: " + ch.msg)
		}
	}
	return nil
}

func (c Config) filesBad() bool {
	return c.Version != 1 || c.SettingsFile == "" || c.ThemeFile == "" || c.Needs.StateFile == ""
}

func (c Config) runBad() bool {
	return c.Run.TimeoutSeconds < 1 || c.Run.GraceFD < 3 || c.Run.ReplayDefaultDays < 1 || c.Run.ReplayMaxDays < c.Run.ReplayDefaultDays
}

func (c Config) themeBad() bool {
	s := c.Settings
	return len(s.Modes) == 0 || len(s.Densities) == 0 || len(s.Motions) == 0 || s.MaxTokens < 1
}
