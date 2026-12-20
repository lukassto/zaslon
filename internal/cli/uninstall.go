package cli

import (
	"context"

	"github.com/lukassto/zaslon/internal/settings"
)

// uninstallCmd is `zaslon uninstall`: remove the hooks from the host settings.
type uninstallCmd struct{ shared }

func (c uninstallCmd) Run(_ context.Context, args []string) int {
	fs := c.newFlags("uninstall")
	f := settingsFlags{}
	fs.StringVar(&f.scope, "scope", string(settings.ScopeUser), "")
	fs.BoolVar(&f.dryRun, "dry-run", false, "")
	fs.BoolVar(&f.yes, "yes", false, "")
	fs.BoolVar(&f.diff, "diff", false, "")
	if done, code := c.parse(fs, args, "cli.usage.uninstall"); done {
		return code
	}
	if fs.NArg() > 0 {
		return c.usageError("cli.usage.uninstall", "")
	}
	path, ok := c.settingsPath(settings.Scope(f.scope))
	if !ok {
		return c.scopeError("cli.usage.uninstall", f.scope)
	}
	if !f.dryRun && c.refuseAgent("uninstall", c.guardConfig()) {
		return ExitFail
	}
	mgr, err := c.settingsManager()
	if err != nil {
		return c.fail(err)
	}
	plan, err := mgr.PlanUninstall(path)
	if err != nil {
		return c.fail(err)
	}
	code, _ := c.apply(plan, f, "uninstall")
	return code
}
