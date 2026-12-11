package cli

import (
	"bufio"
	"context"
	"errors"
	"io/fs"
	"path/filepath"
	"strings"

	"github.com/lukassto/zaslon/internal/config"
	"github.com/lukassto/zaslon/internal/migrate"
	"github.com/lukassto/zaslon/internal/policy"
	"github.com/lukassto/zaslon/internal/settings"
)

// backupStamp names the backup of a migrated file.
const backupStamp = "20060102T150405Z"

// migrateCmd is `zaslon migrate [--check] [--dry-run]`: it brings the user
// files (config.yml, the user policy and the project policy) to the format of
// this build. The hook migrates in memory only and never writes, so this is
// the one place where a file is rewritten, and only a person may run it: it
// refuses inside an agent session and confirms on the terminal.
type migrateCmd struct{ shared }

// migrateTarget is one file the command looks at.
type migrateTarget struct {
	name   string
	path   string
	format migrate.Format
	// check validates the migrated bytes before they are written.
	check func(path string, data []byte) error
	// pinned says the file is pinned by hash, so a rewrite voids the pin.
	pinned bool
}

// migrateItem is a target with its content and the outcome of the upgrade.
type migrateItem struct {
	migrateTarget
	old, out []byte
	rep      migrate.Report
}

func (c migrateCmd) Run(_ context.Context, args []string) int {
	fs := c.newFlags("migrate")
	check := fs.Bool("check", false, "")
	dry := fs.Bool("dry-run", false, "")
	if done, code := c.parse(fs, args, "cli.usage.migrate"); done {
		return code
	}
	if fs.NArg() > 0 {
		return c.usageError("cli.usage.migrate", "")
	}
	cfg := c.guardConfig()
	if c.refuseAgent("migrate", cfg) {
		return ExitFail
	}
	pending, ok := c.inspect(c.targets(cfg))
	switch {
	case !ok:
		return ExitFail
	case len(pending) == 0:
		return ExitOK
	case *check:
		c.printf(c.Err, "cli.migrate.needed", "count", itoa(len(pending)))
		return ExitFail
	}
	c.showDiffs(pending)
	if *dry {
		c.printf(c.Out, "cli.settings.dry_run")
		return ExitOK
	}
	return c.writeAll(pending)
}

// targets lists the files of the user, in the order they are reported.
func (c migrateCmd) targets(cfg config.Config) []migrateTarget {
	out := []migrateTarget{
		{name: "config", path: c.configPath(), format: config.Format(), check: config.CheckFile},
		{name: "user policy", path: c.userPolicy(cfg), format: policy.FileFormat()},
	}
	out = append(out, c.policyDirTargets(cfg)...)
	if rel := cfg.Policy.ProjectFile; rel != "" && c.projectDir() != "" {
		out = append(out, migrateTarget{
			name: "project policy", path: filepath.Join(c.projectDir(), rel), format: policy.FileFormat(), pinned: true,
		})
		out = append(out, c.parentPolicyTargets(cfg)...)
	}
	return out
}

// policyDirTargets lists the files of the user policy directories. A directory
// that does not exist is skipped: the engine reports it, this command only
// upgrades files.
func (c migrateCmd) policyDirTargets(cfg config.Config) []migrateTarget {
	var out []migrateTarget
	for _, dir := range cfg.Policy.Dirs {
		entries, err := c.FS.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if n := e.Name(); !e.IsDir() && strings.HasSuffix(n, ".yml") && !strings.HasPrefix(n, ".") {
				out = append(out, migrateTarget{name: "user policy", path: filepath.Join(dir, n), format: policy.FileFormat()})
			}
		}
	}
	return out
}

// parentPolicyTargets lists the project policy files of the parent directories
// of the project, up to the ceiling, that exist. It walks by name: the engine
// compares real names, which only matters for which files it loads.
func (c migrateCmd) parentPolicyTargets(cfg config.Config) []migrateTarget {
	lk := c.policyLookup(cfg, false)
	var out []migrateTarget
	if lk.Ceiling == "" {
		return nil
	}
	for dir := filepath.Dir(lk.ProjectDir); dir != lk.ProjectDir && isUnder(dir, lk.Ceiling); dir = filepath.Dir(dir) {
		file := filepath.Join(dir, lk.ProjectRel)
		if _, err := c.FS.ReadFile(file); err == nil {
			out = append(out, migrateTarget{name: "project policy", path: file, format: policy.FileFormat(), pinned: true})
		}
		if dir == lk.Ceiling {
			break
		}
	}
	return out
}

// isUnder reports whether dir is base or lies below it.
func isUnder(dir, base string) bool {
	rel, err := filepath.Rel(base, dir)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// inspect reads every target and returns the ones that need an upgrade. ok is
// false when a file is unreadable, invalid or newer than this build.
func (c migrateCmd) inspect(targets []migrateTarget) (pending []migrateItem, ok bool) {
	ok = true
	for _, t := range targets {
		it, err := c.upgrade(t)
		switch {
		case errors.Is(err, fs.ErrNotExist):
			c.printf(c.Out, "cli.migrate.absent", "name", t.name, "path", t.path)
		case err != nil:
			c.printf(c.Err, "cli.migrate.problem", "name", t.name, "error", c.errDetail(err))
			ok = false
		case !it.rep.Changed():
			c.printf(c.Out, "cli.migrate.current", "name", t.name, "path", t.path, "version", itoa(it.rep.To))
		default:
			c.printf(c.Out, "cli.migrate.available", "name", t.name, "path", t.path,
				"from", itoa(it.rep.From), "to", itoa(it.rep.To))
			pending = append(pending, it)
		}
	}
	return pending, ok
}

// upgrade reads a target and computes its migrated content. The migrated
// content must load, otherwise the file is left alone.
func (c migrateCmd) upgrade(t migrateTarget) (migrateItem, error) {
	data, err := c.FS.ReadFile(t.path)
	if err != nil {
		return migrateItem{}, err
	}
	out, rep, err := t.format.UpgradeBytes(t.path, data)
	if err != nil {
		return migrateItem{}, err
	}
	if rep.Changed() && t.check != nil {
		if err := t.check(t.path, out); err != nil {
			return migrateItem{}, err
		}
	}
	return migrateItem{migrateTarget: t, old: data, out: out, rep: rep}, nil
}

func (c migrateCmd) showDiffs(items []migrateItem) {
	for _, it := range items {
		c.printf(c.Out, "cli.settings.diff_header", "path", it.path)
		c.line(c.Out, strings.TrimRight(settings.UnifiedDiff(it.path, it.path+" (migrated)", it.old, it.out), "\n"))
	}
}

// writeAll confirms once on the terminal, then backs up and rewrites each file.
func (c migrateCmd) writeAll(items []migrateItem) int {
	if !c.confirmOnTerminal(len(items)) {
		return ExitFail
	}
	for _, it := range items {
		if err := c.rewrite(it); err != nil {
			return c.fail(err)
		}
	}
	return ExitOK
}

// rewrite writes the timestamped backup first and the new content second, both
// atomically, so a failure leaves the original in place.
func (c migrateCmd) rewrite(it migrateItem) error {
	backup := it.path + ".bak-" + c.Now().UTC().Format(backupStamp)
	if err := c.FS.WriteFile(backup, it.old, privateFileMode); err != nil {
		return err
	}
	if err := c.FS.WriteFile(it.path, it.out, privateFileMode); err != nil {
		return err
	}
	c.printf(c.Out, "cli.migrate.backup", "path", backup)
	c.printf(c.Out, "cli.migrate.done", "name", it.name, "path", it.path, "to", itoa(it.rep.To))
	if it.pinned {
		c.printf(c.Out, "cli.migrate.repin", "path", it.path)
	}
	return nil
}

// confirmOnTerminal asks on the controlling terminal. Standard input cannot
// answer: an agent or a pipe controls it. Without a terminal the command
// refuses.
func (c migrateCmd) confirmOnTerminal(count int) bool {
	if c.Tty == nil {
		c.printf(c.Err, "cli.migrate.need_terminal")
		return false
	}
	tty, err := c.Tty()
	if err != nil {
		c.printf(c.Err, "cli.migrate.need_terminal")
		return false
	}
	defer func() { _ = tty.Close() }()
	c.printf(c.Out, "cli.migrate.confirm", "count", itoa(count))
	line, _ := bufio.NewReader(tty).ReadString('\n')
	switch strings.ToLower(strings.TrimSpace(line)) {
	case "y", "yes":
		return true
	}
	c.printf(c.Err, "cli.settings.aborted")
	return false
}
