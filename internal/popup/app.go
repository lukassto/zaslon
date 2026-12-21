package popup

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/lukassto/zaslon/internal/popup/assets"
	"github.com/lukassto/zaslon/internal/popup/bashread"
	"github.com/lukassto/zaslon/internal/popup/conf"
	"github.com/lukassto/zaslon/internal/popup/guard"
	"github.com/lukassto/zaslon/internal/popup/hosts"
	"github.com/lukassto/zaslon/internal/popup/look"
	"github.com/lukassto/zaslon/internal/popup/present"
	"github.com/lukassto/zaslon/internal/popup/sound"
	"github.com/lukassto/zaslon/internal/popup/store"
	"github.com/lukassto/zaslon/internal/popup/text"
	"github.com/lukassto/zaslon/internal/popup/window"
)

// Exit codes of the popup commands.
const (
	ExitOK      = 0
	ExitFailure = 1
	ExitUsage   = 2
)

// Names of the user files in the state directory.
const (
	UserConfig = "config.toml"
	UserTokens = "tokens.toml"
	maxReason  = 200
)

// App wires the layers together. Every collaborator comes from [Env].
type App struct {
	env Env
	m   text.Catalog

	mu     sync.Mutex
	runID  string
	live   *liveRun
	closed bool
}

// liveRun is what the signal handler needs to record a hook the host ended.
type liveRun struct {
	meta    RunMeta
	started time.Time
}

// New loads the message catalog and returns the app.
func New(env Env) (*App, error) {
	m, err := text.LoadCatalog(assets.MessagesTOML)
	if err != nil {
		return nil, fmt.Errorf("popup messages: %w", err)
	}
	return &App{env: env, m: m}, nil
}

// Run runs one subcommand: hook, event, windows, notifier or doctor.
func (a *App) Run(args []string) int {
	if len(args) > 0 {
		switch args[0] {
		case "hook":
			if len(args) == 1 {
				return a.Hook()
			}
		case "event":
			if len(args) == 1 {
				return a.Event()
			}
		case "doctor":
			return a.Doctor(args[1:])
		case "windows":
			return a.Windows(args[1:])
		case "notifier":
			return a.Notifier(args[1:])
		}
	}
	fmt.Fprintln(a.env.Stderr, a.m.T("cli_usage"))
	return ExitUsage
}

func (a *App) warn(s string) { fmt.Fprintln(a.env.Stderr, text.Neutralise(s)) }

func readUser(dir, name string) []byte {
	raw, err := os.ReadFile(filepath.Join(dir, name)) //nolint:gosec // fixed file names in the private state directory
	if err != nil {
		return nil
	}
	return raw
}

func (a *App) loadConfig() (conf.Config, error) {
	return conf.Load(readUser(a.env.StateDir, UserConfig))
}

func (a *App) windowStore(cfg conf.Config) store.Windows {
	return store.NewWindows(a.env.StateDir, a.env.clock, cfg.Windows.MaxMinutes, func(reason string) {
		a.warn(a.m.T("warn_state_invalid", "reason", reason))
	})
}

// Hook answers one PermissionRequest. Any problem prints nothing, so Claude
// Code shows its normal prompt, and the exit code is 0 in every case. A panic
// anywhere, in the decision, the log record or the output, is such a problem: an
// unrecovered panic would exit with code 2, which the host reads as a blocking
// error and not as "no answer".
func (a *App) Hook() (code int) {
	defer func() {
		if recover() != nil {
			code = ExitOK
			a.warnQuietly(a.m.T("warn_hook_failed", "reason", "internal error"))
		}
	}()
	started := a.env.Now()
	a.runID = store.NewRunID()
	defer a.watchSignals()()
	outcome, reason := Outcome{Behavior: Fallback}, window.ReasonError
	func() {
		defer func() {
			if r := recover(); r != nil {
				a.warn(a.m.T("warn_hook_failed", "reason", "internal error"))
			}
		}()
		var err error
		outcome, err = a.decide()
		switch {
		case err == nil && outcome.Result != nil:
			reason = outcome.Result.Reason
		case err != nil:
			outcome = Outcome{Behavior: Fallback}
			if isInput(err) {
				reason = window.ReasonParseError
			}
			a.warn(a.m.T("warn_hook_failed", "reason", clip(err.Error())))
		}
	}()
	if !a.finish() {
		return ExitOK // the host ended this hook and the signal handler wrote the record
	}
	a.record(outcome, reason, started)
	if out := Render(outcome); out != "" {
		fmt.Fprintln(a.env.Stdout, out)
	}
	return ExitOK
}

// warnQuietly says a problem on stderr and survives a stderr that panics, the
// last thing the recover of Hook may do.
func (a *App) warnQuietly(msg string) {
	defer func() { _ = recover() }()
	a.warn(msg)
}

func isInput(err error) bool { return strings.Contains(err.Error(), present.ErrInput.Error()) }

func clip(s string) string {
	r := []rune(s)
	return string(r[:min(maxReason, len(r))])
}

func (a *App) decide() (Outcome, error) {
	raw, err := io.ReadAll(a.env.Stdin)
	if err != nil {
		return Outcome{}, fmt.Errorf("read input: %w", err)
	}
	h, err := present.ParseHookInput(raw)
	if err != nil {
		return Outcome{}, err
	}
	cfg, err := a.loadConfig()
	if err != nil {
		return Outcome{}, err
	}
	tok, err := look.Load(readUser(a.env.StateDir, UserTokens))
	if err != nil {
		return Outcome{}, err
	}
	svc := a.service(cfg, tok)
	return svc.decide(h, raw), nil
}

func (a *App) service(cfg conf.Config, tok *look.Tokens) *service {
	e := a.env
	var guardRun *window.GuardRun
	if e.Matcher != nil && cfg.Learn.Enabled && e.Binary != "" {
		guardRun = &window.GuardRun{Path: e.Binary, Env: guard.Env(e.Getenv, cfg.Learn.EnvPass), TimeoutMS: cfg.Learn.ApplyTimeoutMS}
	}
	planner := sound.Planner{Dir: e.StateDir, Sound: tok.Sound, Clock: e.clock, SystemSounds: sound.SystemSounds}
	runner := e.Runner
	if runner == nil {
		runner = window.Osascript{
			Spawn: e.spawner(), Style: window.NewStyle(cfg, tok, guardRun), StateDir: e.StateDir, Program: e.osascript(),
			Sound: func() sound.Plan { return planner.Next(false) }, Player: e.player(), SoundTool: e.afplay(), Process: e.process(),
		}
	}
	resolver := hosts.Resolver{Cfg: cfg.Hosts, Getenv: e.Getenv, Executable: e.executable()}
	return &service{
		cfg: cfg, m: a.m, rules: bashread.NewShapeRules(cfg.Shape), windows: a.windowStore(cfg),
		events: store.NewEvents(e.StateDir, e.clock), slots: store.NewSlots(e.StateDir, e.clock, cfg.Popup.StackMax, cfg.Popup.StackStaleMinutes*60), step: tok.Size.WindowOffset, runner: runner, matcher: e.Matcher, env: e, warn: a.warn,
		presenter: present.NewPresenter(a.m, cfg, e.Home).WithReviewer(e.Reviewer), hosts: resolver,
		notify: a.notifyFunc(), begin: a.begin,
	}
}

// keepRuns is the size of the run history; a broken configuration still keeps the default.
func (a *App) keepRuns() int {
	cfg, err := a.loadConfig()
	if err != nil {
		cfg, _ = conf.Load(nil)
	}
	return cfg.Diagnostics.RunHistory
}

// record writes last-run.json and the run history and says on stderr when the popup gave no answer.
func (a *App) record(o Outcome, reason string, started time.Time) {
	m := a.m
	res := o.Result
	if res == nil {
		res = &window.Result{}
	}
	elapsed := o.ElapsedMS
	if elapsed == 0 {
		elapsed = max(0, int(a.env.Now().Sub(started)/time.Millisecond))
	}
	run := store.Run{ID: a.runID, Reason: reason, Behavior: string(o.Behavior), Call: o.Meta.Call, Session: o.Meta.Session, Tool: o.Meta.Tool, Subagent: o.Meta.Subagent, Slot: o.Meta.Slot, ButtonIndex: res.ButtonIndex, ElapsedMS: elapsed, ExitCode: res.ExitCode, Stderr: res.Stderr, Window: res.Window, Learn: res.Learn}
	if res.Sound != nil {
		run.Sound = soundMap(res.Sound)
	}
	logPath := filepath.Join(a.env.StateDir, store.LogFile)
	if err := store.WriteRun(a.env.StateDir, a.env.clock(), run, a.keepRuns()); err != nil {
		a.warn(m.T("warn_log_failed", "log", logPath, "reason", "state error"))
	}
	if reason == window.ReasonAnswered || reason == window.ReasonWindowAllowed {
		return
	}
	detail, code := "", "none"
	if res.Stderr != "" {
		detail = m.T("warn_detail", "text", res.Stderr)
	}
	if res.ExitCode != nil {
		code = strconv.Itoa(*res.ExitCode)
	}
	a.warn(m.T("warn_not_answered", "reason", reason, "code", code, "ms", strconv.Itoa(elapsed), "detail", detail, "log", logPath))
}
