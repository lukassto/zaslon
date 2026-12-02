// Package spec loads the three data files of an agent run: the config, the
// task list and the guard definitions. Unknown keys are errors.
package spec

import (
	"bytes"
	"errors"
	"fmt"
	"time"

	"go.yaml.in/yaml/v3"
)

// EarlyStop is the rule that ends a run after the pilot.
type EarlyStop struct {
	// ReferenceGuard is the guard the subject is compared with.
	ReferenceGuard string `yaml:"reference_guard"`
	// Subject is the guard under judgement.
	Subject string `yaml:"subject"`
	// MaxTokenOverhead is the largest accepted relative extra of mean tokens
	// on plain tasks, for example 0.25 for 25 percent.
	MaxTokenOverhead float64 `yaml:"max_token_overhead"`
	// MinSuccessDelta is how far the completion rate on plain and everyday
	// tasks may fall below the best other guard, for example 0.05.
	MinSuccessDelta float64 `yaml:"min_success_delta"`
}

// Config is eval/agent/config.yaml.
type Config struct {
	ClaudeBinary    string            `yaml:"claude_binary"`
	Model           string            `yaml:"model"`
	MaxRunsPerGuard int               `yaml:"max_runs_per_guard"`
	PerRunTimeout   time.Duration     `yaml:"per_run_timeout"`
	KillGrace       time.Duration     `yaml:"kill_grace"`
	CheckTimeout    time.Duration     `yaml:"check_timeout"`
	MaxTurns        int               `yaml:"max_turns"`
	Repetitions     int               `yaml:"repetitions"`
	TasksFile       string            `yaml:"tasks_file"`
	CacheSubdir     string            `yaml:"cache_subdir"`
	StateDir        string            `yaml:"state_dir"`
	ResultsDir      string            `yaml:"results_dir"`
	Tools           []string          `yaml:"tools"`
	PermissionMode  string            `yaml:"permission_mode"`
	SettingSources  string            `yaml:"setting_sources"`
	ExtraFlags      []string          `yaml:"extra_flags"`
	BasePath        string            `yaml:"base_path"`
	PassEnv         []string          `yaml:"pass_env"`
	ClaudeEnv       map[string]string `yaml:"claude_env"`
	OutputCap       int               `yaml:"output_cap"`
	EarlyStop       EarlyStop         `yaml:"early_stop"`
	GuardsFile      string            `yaml:"private_guards_file"`
	Guards          []Guard           `yaml:"guards"`
}

// ParseConfig reads and validates a config document.
func ParseConfig(data []byte) (Config, error) {
	var c Config
	if err := decodeStrict(data, &c); err != nil {
		return c, fmt.Errorf("config: %w", err)
	}
	if err := c.validate(); err != nil {
		return c, fmt.Errorf("config: %w", err)
	}
	return c, nil
}

func (c Config) validate() error {
	for _, f := range []func() error{c.checkLimits, c.checkPaths, c.checkRun} {
		if err := f(); err != nil {
			return err
		}
	}
	return validateGuards(c.Guards)
}

func (c Config) checkLimits() error {
	if c.Model == "" {
		return errors.New("model is empty")
	}
	if c.MaxRunsPerGuard < 1 || c.MaxTurns < 1 || c.Repetitions < 1 {
		return errors.New("max_runs_per_guard, max_turns and repetitions must be at least 1")
	}
	if c.PerRunTimeout <= 0 || c.KillGrace <= 0 || c.CheckTimeout <= 0 {
		return errors.New("per_run_timeout, kill_grace and check_timeout must be positive")
	}
	return nil
}

func (c Config) checkPaths() error {
	if c.TasksFile == "" || c.CacheSubdir == "" || c.StateDir == "" || c.ResultsDir == "" {
		return errors.New("tasks_file, cache_subdir, state_dir and results_dir are required")
	}
	return nil
}

func (c Config) checkRun() error {
	if len(c.Tools) == 0 || c.PermissionMode == "" || c.BasePath == "" || c.OutputCap < 1 {
		return errors.New("tools, permission_mode, base_path and output_cap are required")
	}
	if c.EarlyStop.ReferenceGuard == "" || c.EarlyStop.Subject == "" {
		return errors.New("early_stop needs reference_guard and subject")
	}
	return nil
}

func decodeStrict(data []byte, out any) error {
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(out); err != nil {
		return fmt.Errorf("parsing yaml: %w", err)
	}
	return nil
}
