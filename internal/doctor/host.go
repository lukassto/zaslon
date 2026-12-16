package doctor

import (
	"context"
	"strings"
	"time"

	"github.com/lukassto/zaslon/internal/settings"
)

// Env is everything the host checks read from the outside world.
type Env struct {
	FS     settings.ReadFS
	Runner Runner
	// Hook starts the registered hook for the self test. Without it the
	// self test is not part of the checks.
	Hook CommandRunner
	// TempDir creates a private temporary directory for the self test and
	// returns it with the function that removes it again.
	TempDir func(pattern string) (dir string, cleanup func(), err error)
	// LookPath finds a program on the PATH without running it, for the
	// prerequisites of the host sandbox. Without it they are not checked.
	LookPath func(name string) (string, error)
	// Getenv reads the environment, the self test passes PATH on to the hook.
	Getenv func(string) string
	// Home is the home directory, ConfigDir the value of CLAUDE_CONFIG_DIR.
	Home, ConfigDir string
	// ProjectDir is the directory Claude Code starts in, the place the agent
	// can write to.
	ProjectDir string
	// GOOS selects the managed settings directory.
	GOOS string
	// InstallHint is the command that registers the hook, shown in fixes.
	InstallHint string
	// VersionTimeout bounds `claude --version`, the embedded default if zero.
	VersionTimeout time.Duration
	// MinVersion is the oldest Claude Code that honours onFailure, the
	// settings default if empty.
	MinVersion string
	// ClaudeCommand is the host command that prints its version, the embedded
	// default if empty.
	ClaudeCommand string
	// RequiredTools are the tool names the matcher must cover, the embedded
	// list if empty.
	RequiredTools []string
	// MessageIDs renders the texts of the checks as marks of their id and
	// parameters instead of sentences. A program that words them in another
	// language asks for it and turns them into sentences with [Decode]. The
	// package itself loads no language.
	MessageIDs bool
}

// Check IDs of the host layer.
const (
	IDHookPre    = "host.hook.pre"
	IDHookPost   = "host.hook.post"
	IDHookPrompt = "host.hook.prompt"
	IDOnFailure  = "host.onfailure"
	IDMatcher    = "host.matcher"
	IDEnv        = "host.env"
	IDBinary     = "host.binary"
	IDVersion    = "host.claude-version"
	IDSwitches   = "host.hooks-disabled"
	IDWritable   = "host.settings-writable"
	IDSources    = "host.sources"
	IDSandbox    = "host.sandbox"
	IDSelftest   = "host.selftest"
)

// hostChecks holds the state the checks share: the settings are read once.
type hostChecks struct {
	env     Env
	cfg     Config
	st      settings.Config
	sources []settings.Source
	an      settings.Analysis
	posture settings.Posture
	loaded  bool
}

func (h *hostChecks) load() {
	if h.loaded {
		return
	}
	h.loaded = true
	h.sources = h.st.LoadSources(h.env.FS, h.env.Home, h.env.ConfigDir, h.env.ProjectDir, h.st.ManagedDir(h.env.GOOS))
	h.an = h.st.Analyze(h.sources)
	h.posture = h.st.ReadPosture(h.sources)
}

func (h *hostChecks) minVersion() string {
	if h.env.MinVersion != "" {
		return h.env.MinVersion
	}
	return h.st.MinOnFailureVersion()
}

func (h *hostChecks) tools() []string {
	if len(h.env.RequiredTools) > 0 {
		return h.env.RequiredTools
	}
	return h.cfg.Host.RequiredTools
}

func (h *hostChecks) hint() string {
	if h.env.InstallHint != "" {
		return h.env.InstallHint
	}
	return h.cfg.Host.InstallHint
}

func (h *hostChecks) text(id string, kv ...string) string { return h.cfg.Text(id, kv...) }

// HostChecks returns the checks that need only the host layer. They share
// one read of the settings files, so run them in order with Run.
func HostChecks(env Env) []Check {
	h := &hostChecks{env: env, cfg: MustDefaults().marked(env.MessageIDs), st: settings.MustDefaults()}
	sync := func(f func() Result) func(context.Context) Result {
		return func(context.Context) Result { return f() }
	}
	checks := []Check{
		{IDHookPre, h.title(IDHookPre), sync(func() Result { return h.registered(h.event("pre")) })},
		{IDHookPost, h.title(IDHookPost), sync(func() Result { return h.registered(h.event("post")) })},
		{IDHookPrompt, h.title(IDHookPrompt), sync(func() Result { return h.registeredObserver(h.event("prompt")) })},
		{IDOnFailure, h.title(IDOnFailure), sync(h.onFailure)},
		{IDMatcher, h.title(IDMatcher), sync(h.matcher)},
		{IDEnv, h.title(IDEnv), sync(h.guardEnv)},
		{IDBinary, h.title(IDBinary), sync(h.binary)},
		{IDVersion, h.title(IDVersion), h.version},
		{IDSwitches, h.title(IDSwitches), sync(h.switches)},
		{IDSources, h.title(IDSources), sync(h.opaqueSources)},
		{IDWritable, h.title(IDWritable), sync(h.writable)},
		{IDSandbox, h.title(IDSandbox), sync(h.sandbox)},
	}
	if env.Hook != nil {
		checks = append(checks, Check{IDSelftest, h.title(IDSelftest), h.selftest})
	}
	return checks
}

func (h *hostChecks) title(id string) string { return h.text("title." + id) }

// event maps the hook subcommand to the host event of the settings.
func (h *hostChecks) event(arg string) string { return h.st.EventFor(arg) }

func scopes(regs []settings.Registration) string {
	seen := map[string]bool{}
	var out []string
	for _, r := range regs {
		s := string(r.Scope) + " (" + r.Path + ")"
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return strings.Join(out, ", ")
}

// noHook is the answer of checks that look at an active hook when there is
// none. The registration checks already fail in that case, so this is only a
// warning that points at them.
func (h *hostChecks) noHook() Result {
	return Result{Status: Warn, Detail: h.text("nohook.detail"), Fix: h.text("nohook.fix")}
}
