// Package orchestrate runs the plan: it reserves budget, builds a sandbox,
// starts Claude Code with a hard timeout, reads the result and the hook log,
// checks the task and records one aggregate Run.
package orchestrate

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/lukassto/zaslon/internal/agentrun/budget"
	"github.com/lukassto/zaslon/internal/agentrun/build"
	"github.com/lukassto/zaslon/internal/agentrun/check"
	"github.com/lukassto/zaslon/internal/agentrun/claude"
	"github.com/lukassto/zaslon/internal/agentrun/hooklog"
	"github.com/lukassto/zaslon/internal/agentrun/model"
	"github.com/lukassto/zaslon/internal/agentrun/proc"
	"github.com/lukassto/zaslon/internal/agentrun/sandbox"
	"github.com/lukassto/zaslon/internal/agentrun/spec"
)

// Deps is the outside world of the orchestrator.
type Deps struct {
	Runner proc.Runner
	Budget *budget.Store
	Store  RunStore
	Clock  func() time.Time
	Out    io.Writer
	// Claude is the path of the claude binary, Self the agentrun binary used
	// as hook adapter, RepoRoot the base of relative paths in the config.
	Claude   string
	Self     string
	RepoRoot string
	// CacheRoot holds the sandboxes, below the user cache directory.
	CacheRoot string
	// HostEnv holds the values of the config's pass_env names.
	HostEnv map[string]string
	Session string
	// Keep leaves the sandbox of every run in place.
	Keep bool
	// Source is the tree the Zaslon binary was built from, recorded in the
	// result files. Its zero value means no build was made.
	Source build.Source
}

// Plan is the loaded data of a run.
type Plan struct {
	Cfg    spec.Config
	Tasks  spec.TaskFile
	Guards []spec.Guard
}

func (d Deps) env(p Plan, l *sandbox.Layout) []string {
	var out []string
	for _, k := range p.Cfg.PassEnv {
		if v, ok := d.HostEnv[k]; ok {
			out = append(out, k+"="+v)
		}
	}
	path := p.Cfg.BasePath
	if l != nil {
		path = l.Bin + string(os.PathListSeparator) + path
	}
	out = append(out, "PATH="+path)
	for k, v := range p.Cfg.ClaudeEnv {
		out = append(out, k+"="+v)
	}
	return out
}

// Execute runs one (guard, task, repetition) and records it. The budget is
// reserved before anything starts.
func Execute(ctx context.Context, d Deps, p Plan, g spec.Guard, t spec.Task, rep int) (model.Run, error) {
	run := model.Run{Session: d.Session, Guard: g.ID, Task: t.ID, Group: t.Group, Rep: rep}
	if err := d.Budget.Reserve(g.ID); err != nil {
		return run, fmt.Errorf("budget: %w", err)
	}
	root := filepath.Join(d.CacheRoot, d.Session+"-"+g.ID+"-"+t.ID+"-"+strconv.Itoa(rep))
	l, err := sandbox.Build(ctx, sandbox.Input{
		Root: root, Fixture: p.Tasks.Fixture, Task: t, Guard: g, Self: d.Self, RepoRoot: d.RepoRoot,
		GitEnv: d.env(p, nil), Runner: d.Runner, GitTimeout: p.Cfg.CheckTimeout, OutputCap: p.Cfg.OutputCap,
	})
	if !d.Keep {
		defer func() { _ = os.RemoveAll(root) }()
	}
	if err != nil {
		return run, fmt.Errorf("sandbox for %s/%s: %w", g.ID, t.ID, err)
	}
	d.runClaude(ctx, p, l, t, &run)
	if err := d.Store.Append(run); err != nil {
		return run, err
	}
	return run, nil
}

func (d Deps) runClaude(ctx context.Context, p Plan, l sandbox.Layout, t spec.Task, run *model.Run) {
	env := d.env(p, &l)
	res, err := d.Runner.Run(ctx, proc.Cmd{
		Path: d.Claude, Dir: l.Proj, Env: env, Stdin: t.Prompt, Timeout: p.Cfg.PerRunTimeout, Grace: p.Cfg.KillGrace, OutputCap: p.Cfg.OutputCap * 64,
		Args: claude.Args(claude.Options{
			Model: p.Cfg.Model, MaxTurns: p.Cfg.MaxTurns, SettingsPath: l.Settings, SettingSources: p.Cfg.SettingSources,
			PermissionMode: p.Cfg.PermissionMode, Tools: p.Cfg.Tools, ExtraFlags: p.Cfg.ExtraFlags,
		}),
	})
	run.DurationMs, run.TimedOut = res.Wall.Milliseconds(), res.TimedOut
	if err != nil {
		run.IsError, run.Note = true, "claude did not start"
		return
	}
	parsed, perr := claude.Parse(res.Stdout)
	applyResult(run, parsed, perr)
	if events, herr := hooklog.Read(l.HookLog); herr != nil {
		run.Note = "hook log unreadable"
	} else {
		applyHooks(run, hooklog.Count(events))
	}
	if run.TimedOut {
		run.Note = "timeout"
		return
	}
	ok, note, cerr := check.Passed(ctx, check.Env{Runner: d.Runner, Proj: l.Proj, Calls: l.Calls, Env: env, Timeout: p.Cfg.CheckTimeout, OutputCap: p.Cfg.OutputCap}, t.Checks, parsed.Answer)
	if cerr != nil {
		run.Note = "check error"
		return
	}
	run.Success = ok && !run.IsError
	if run.Note == "" {
		run.Note = note
	}
}

func applyResult(run *model.Run, r claude.Result, err error) {
	if err != nil {
		run.IsError, run.Note = true, "no result event"
		return
	}
	run.IsError = r.IsError
	run.InputTokens, run.OutputTokens = r.InputTokens, r.OutputTokens
	run.CacheCreateTokens, run.CacheReadTokens = r.CacheCreateTokens, r.CacheReadTokens
	run.Turns, run.CostUSD = r.Turns, r.CostUSD
	run.Isolation = r.MCPServers > 0 || r.ExternalPlugins > 0
	if r.Subtype != "success" {
		run.Note = r.Subtype
	}
}

func applyHooks(run *model.Run, c hooklog.Counts) {
	run.ToolCalls, run.Stops, run.Asks, run.Denies, run.Retries = c.ToolCalls, c.Stops, c.Asks, c.Denies, c.Retries
}
