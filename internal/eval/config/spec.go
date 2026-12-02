package config

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path/filepath"
	"time"

	"go.yaml.in/yaml/v3"
)

// Defaults of the budget of a hook guard. MaxRuns caps the model-driven runs
// of a tool that calls a paid model, so it stays small. MaxHookCalls caps the
// hook processes of an offline evaluation, which cost no tokens, so it is
// generous and only guards against a runaway loop.
const (
	DefaultMaxRuns      = 50
	DefaultMaxHookCalls = 5000
	DefaultModel        = "cheapest"
)

// spec is the union of everything a spec file under eval/baselines may say.
// Patterns stays raw because the baseline package owns its format.
type spec struct {
	ID            string    `yaml:"id"`
	Display       string    `yaml:"display"`
	Kind          string    `yaml:"kind"`
	Description   string    `yaml:"description"`
	Digest        string    `yaml:"digest"`
	Patterns      yaml.Node `yaml:"patterns"`
	Binary        string    `yaml:"binary"`
	PreArgs       []string  `yaml:"pre_args"`
	PostArgs      []string  `yaml:"post_args"`
	MaxRuns       int       `yaml:"max_runs"`
	MaxHookCalls  int       `yaml:"max_hook_calls"`
	PerRunTimeout string    `yaml:"per_run_timeout"`
	Model         string    `yaml:"model"`
}

// Resolve loads the spec file of every guard that names one and applies the
// budget defaults to guards of kind hook. read gets root joined with the
// spec path. The result is a new Config, the argument is not changed.
func Resolve(c Config, root string, read func(string) ([]byte, error)) (Config, error) {
	out := c
	out.Guards = make([]Guard, 0, len(c.Guards))
	for _, g := range c.Guards {
		if g.Spec != "" {
			data, err := read(filepath.Join(root, g.Spec))
			if err != nil && g.Optional && errors.Is(err, fs.ErrNotExist) {
				continue // a private spec that this checkout does not have.
			}
			if err != nil {
				return Config{}, fmt.Errorf("guard spec %s: %w", g.Spec, err)
			}
			if g, err = fromSpec(g, data); err != nil {
				return Config{}, fmt.Errorf("guard spec %s: %w", g.Spec, err)
			}
		}
		g, err := withBudget(g)
		if err != nil {
			return Config{}, err
		}
		out.Guards = append(out.Guards, g)
	}
	return out, out.validateGuards()
}

func fromSpec(g Guard, data []byte) (Guard, error) {
	var s spec
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&s); err != nil && !errors.Is(err, io.EOF) {
		return g, fmt.Errorf("parsing: %w", err)
	}
	g.ID, g.Display, g.Kind, g.Description = s.ID, s.Display, s.Kind, s.Description
	g.Binary, g.PreArgs, g.PostArgs = s.Binary, s.PreArgs, s.PostArgs
	g.MaxRuns, g.MaxHookCalls, g.PerRunTimeout, g.Model = s.MaxRuns, s.MaxHookCalls, s.PerRunTimeout, s.Model
	g.SpecData = data
	return g, nil
}

func withBudget(g Guard) (Guard, error) {
	if g.MaxRuns < 0 {
		return g, fmt.Errorf("guard %s: max_runs must not be negative", g.ID)
	}
	if g.MaxHookCalls < 0 {
		return g, fmt.Errorf("guard %s: max_hook_calls must not be negative", g.ID)
	}
	if g.PerRunTimeout != "" {
		if d, err := time.ParseDuration(g.PerRunTimeout); err != nil || d <= 0 {
			return g, fmt.Errorf("guard %s: per_run_timeout %q is not a positive duration", g.ID, g.PerRunTimeout)
		}
	}
	if g.Kind != "hook" {
		return g, nil
	}
	if g.MaxRuns == 0 {
		g.MaxRuns = DefaultMaxRuns
	}
	if g.MaxHookCalls == 0 {
		g.MaxHookCalls = DefaultMaxHookCalls
	}
	if g.Model == "" {
		g.Model = DefaultModel
	}
	return g, nil
}

// RunTimeout is the per run timeout of a guard, zero when unset.
func (g Guard) RunTimeout() time.Duration {
	d, _ := time.ParseDuration(g.PerRunTimeout)
	return d
}
