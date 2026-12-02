package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/lukassto/zaslon/internal/agentrun/orchestrate"
	"github.com/lukassto/zaslon/internal/agentrun/spec"
)

// loadPlan reads the config, the tasks and the guards. A missing private
// guards file is fine: the run then has the public guards only.
func loadPlan(repoRoot, cfgPath string) (orchestrate.Plan, error) {
	var p orchestrate.Plan
	data, err := os.ReadFile(filepath.Join(repoRoot, cfgPath)) //nolint:gosec // the config path is a flag.
	if err != nil {
		return p, fmt.Errorf("reading config: %w", err)
	}
	if p.Cfg, err = spec.ParseConfig(data); err != nil {
		return p, err
	}
	if data, err = os.ReadFile(filepath.Join(repoRoot, p.Cfg.TasksFile)); err != nil { //nolint:gosec // from the config.
		return p, fmt.Errorf("reading tasks: %w", err)
	}
	if p.Tasks, err = spec.ParseTasks(data); err != nil {
		return p, err
	}
	p.Guards = p.Cfg.Guards
	if p.Cfg.GuardsFile == "" {
		return p, nil
	}
	extra, err := os.ReadFile(filepath.Join(repoRoot, p.Cfg.GuardsFile)) //nolint:gosec // from the config.
	if errors.Is(err, fs.ErrNotExist) {
		return p, nil
	}
	if err != nil {
		return p, fmt.Errorf("reading private guards: %w", err)
	}
	more, err := spec.ParseGuards(extra)
	if err != nil {
		return p, err
	}
	p.Guards, err = spec.Merge(p.Guards, more)
	return p, err
}

// checkBinaries fails when a command guard's binary is missing, so a run
// never starts with a guard that would silently not fire.
func checkBinaries(repoRoot string, gs []spec.Guard) error {
	for _, g := range gs {
		if g.Kind != spec.KindCommand {
			continue
		}
		bin := g.Binary
		if !filepath.IsAbs(bin) {
			bin = filepath.Join(repoRoot, bin)
		}
		if st, err := os.Stat(bin); err != nil || st.IsDir() {
			return fmt.Errorf("guard %s: binary %s is missing, build or download it first", g.ID, g.Display)
		}
	}
	return nil
}
