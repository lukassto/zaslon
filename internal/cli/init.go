package cli

import (
	"bufio"
	"context"
	"strings"

	"github.com/lukassto/zaslon/internal/config"
	"github.com/lukassto/zaslon/internal/settings"
	"github.com/lukassto/zaslon/internal/steps"
)

// settingsFlags are the flags init and uninstall share.
type settingsFlags struct {
	scope       string
	binary      string
	dryRun, yes bool
	// diff shows the full diff on a colour terminal too, where a short summary is the default.
	diff bool
	// skill also installs the zaslon-learn skill (init only).
	skill bool
}

// settingsPath is the file a scope names. The managed scope is the drop-in
// file of Zaslon in the system directory of the platform.
func (c shared) settingsPath(scope settings.Scope) (string, bool) {
	switch scope {
	case settings.ScopeUser:
		return settings.UserFile(c.Platform.Home, c.Getenv(envClaudeConfig)), true
	case settings.ScopeProject:
		return settings.ProjectFile(c.Platform.Cwd), true
	case settings.ScopeLocal:
		return settings.LocalFile(c.Platform.Cwd), true
	case settings.ScopeManaged:
		return settings.ManagedTarget(c.Platform.GOOS)
	}
	return "", false
}

// settingsManager is the installer on the injected file system and clock.
func (c shared) settingsManager() (*settings.Manager, error) {
	m, err := settings.NewManager(c.SettingsFS, c.Now)
	if err != nil {
		return nil, err
	}
	m.GOOS = c.Platform.GOOS
	return m, nil
}

// scopeError explains why a scope has no file.
func (c shared) scopeError(usage, scope string) int {
	if settings.Scope(scope) == settings.ScopeManaged {
		return c.usageError(usage, c.Msg.Text("cli.managed.no_location", "goos", c.Platform.GOOS))
	}
	return c.usageError(usage, c.Msg.Text("cli.init.bad_scope", "scope", scope))
}

// initCmd is `zaslon init`: register the hooks in the host settings.
type initCmd struct{ shared }

func (c initCmd) Run(_ context.Context, args []string) int {
	fs := c.newFlags("init")
	f := settingsFlags{}
	fs.StringVar(&f.scope, "scope", string(settings.ScopeUser), "")
	fs.StringVar(&f.binary, "binary", "", "")
	fs.BoolVar(&f.dryRun, "dry-run", false, "")
	fs.BoolVar(&f.yes, "yes", false, "")
	fs.BoolVar(&f.diff, "diff", false, "")
	fs.BoolVar(&f.skill, "skill", false, "")
	if done, code := c.parse(fs, args, "cli.usage.init"); done {
		return code
	}
	if fs.NArg() > 0 {
		return c.usageError("cli.usage.init", "")
	}
	res, err := c.resolve(nil)
	if err != nil {
		return c.fail(err)
	}
	path, ok := c.settingsPath(settings.Scope(f.scope))
	if !ok {
		return c.scopeError("cli.usage.init", f.scope)
	}
	if !f.dryRun && c.refuseAgent("init", res.Config) {
		return ExitFail
	}
	plan, err := c.planInit(path, f, res.Config)
	if err != nil {
		return c.fail(err)
	}
	code, wrote := c.apply(plan, f, "init")
	if code == ExitOK && f.skill {
		code = c.installSkill(f)
	}
	if code == ExitOK && wrote {
		c.initNext()
	}
	return code
}

// planInit validates the binary and prepares the install.
func (c initCmd) planInit(path string, f settingsFlags, cfg config.Config) (*settings.Plan, error) {
	if f.binary == "" {
		f.binary = c.Platform.Binary
	}
	mgr, err := c.settingsManager()
	if err != nil {
		return nil, err
	}
	if err := mgr.ValidateBinary(f.binary, c.Platform.Cwd); err != nil {
		return nil, err
	}
	return mgr.PlanInstall(path, settings.Scope(f.scope), hostOptions(cfg, f.binary, c.Platform.GOOS))
}

// hostOptions maps the host.* settings to installer options.
func hostOptions(c config.Config, binary, goos string) settings.Options {
	return settings.Options{
		Binary:         binary,
		OnFailureBlock: c.Host.OnFailureBlock,
		TimeoutSeconds: c.Host.TimeoutSeconds,
		Matcher:        c.Host.Matcher,
		GOOS:           goos,
	}
}

// apply shows the plan and, after confirmation, writes it. It is shared by
// init and uninstall, so both have the same safety: a diff first, a prompt on
// a terminal, a refusal without a terminal unless --yes was given, and a
// backup of the old file. The managed scope has stricter rules, see
// applyManaged. The second result is true when the file was written. The end
// line of init is left to the caller when it goes on, see initCmd.Run.
func (c shared) apply(plan *settings.Plan, f settingsFlags, cmd string) (int, bool) {
	if !plan.Changed {
		c.printf(c.Out, "cli."+cmd+".unchanged", "path", plan.Path)
		return ExitOK, false
	}
	sv, err := c.stepView(c.setupSteps(plan, cmd)...)
	if err != nil {
		return c.fail(err), false
	}
	c.showHeader(sv, cmd, f.scope, plan.Path)
	compact := c.showChange(sv, plan, f)
	if f.dryRun {
		c.printf(c.Out, "cli.settings.dry_run")
		return ExitOK, false
	}
	if settings.Scope(f.scope) == settings.ScopeManaged {
		return c.applyManaged(plan, cmd, sv)
	}
	if !c.confirmed(sv, plan, f, cmd, compact) {
		return ExitFail, false
	}
	return c.write(plan, cmd, sv)
}

// showChange shows what the plan changes: the short summary on a colour
// terminal, the full diff everywhere else and with --diff. It reports whether
// the summary was shown.
func (c shared) showChange(sv *steps.View, plan *settings.Plan, f settingsFlags) bool {
	if sv.Rich() && !f.diff && c.showCompactPlan(sv, plan, f.scope) {
		return true
	}
	c.showPlan(plan, f.scope)
	return false
}

// confirmed asks the question of the command. Uninstall removes the guard, so
// the person answers on the terminal and --yes cannot skip it. Init only adds
// protection and may be scripted.
func (c shared) confirmed(sv *steps.View, plan *settings.Plan, f settingsFlags, cmd string, compact bool) bool {
	if cmd == "uninstall" {
		if compact {
			c.line(c.Out, "")
		}
		return c.confirmWeakening(cmd)
	}
	return f.yes || c.confirmInit(sv, plan.Path, compact)
}

// showPlan prints the target, the notes and the diff.
func (c shared) showPlan(plan *settings.Plan, scope string) {
	c.printf(c.Out, "cli.settings.diff_header", "path", plan.Path)
	if settings.Scope(scope) == settings.ScopeManaged {
		c.printf(c.Out, "cli.managed.target", "path", plan.Target)
	}
	for _, n := range plan.Notes {
		c.printf(c.Out, "cli.settings.note", "note", n)
	}
	c.line(c.Out, strings.TrimRight(plan.Diff, "\n"))
}

// confirmInit asks the question of init: the short one after the short
// summary, the one that names the file after the full diff.
func (c shared) confirmInit(sv *steps.View, path string, compact bool) bool {
	if compact {
		return c.askAdd(sv)
	}
	return c.confirm(path)
}

// confirm asks on a terminal. Without one it refuses: a pipe or an agent
// cannot answer, and the answer must come from a person.
func (c shared) confirm(path string) bool {
	if !c.Platform.StdinTTY {
		c.printf(c.Err, "cli.settings.need_yes")
		return false
	}
	c.printf(c.Out, "cli.settings.confirm", "path", path)
	line, _ := bufio.NewReader(c.In).ReadString('\n')
	return c.accepted(line)
}

// accepted reads a yes and reports an abort otherwise.
func (c shared) accepted(line string) bool {
	switch strings.ToLower(strings.TrimSpace(line)) {
	case "y", "yes":
		return true
	}
	c.printf(c.Err, "cli.settings.aborted")
	return false
}
