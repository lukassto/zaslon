package cli

import (
	"path/filepath"

	"github.com/lukassto/zaslon/internal/settings"
	"github.com/lukassto/zaslon/internal/steps"
)

// setupSteps are the steps of writing a plan: the backup of an existing file
// and the change of the hooks.
func (c shared) setupSteps(plan *settings.Plan, cmd string) []string {
	if plan.Exists {
		return []string{stepBackup, c.hooksStep(cmd)}
	}
	return []string{c.hooksStep(cmd)}
}

// write applies a confirmed plan and shows its steps. It reports whether the
// file was written. A failed write stops the list, the error follows below it.
func (c shared) write(plan *settings.Plan, cmd string, sv *steps.View) (int, bool) {
	if sv.Rich() {
		c.line(c.Out, "")
	}
	sv.Begin()
	// End gives the cursor back on every way out, a panic included.
	defer sv.End()
	backup, err := plan.Apply(c.Now())
	if err != nil {
		if backup != "" {
			sv.Finish(stepBackup, steps.OK, filepath.Base(backup))
		}
		sv.Fail(c.Msg.Text("cli.setup.failed"))
		sv.End()
		return c.fail(err), false
	}
	if plan.Exists {
		name := ""
		if backup != "" {
			name = filepath.Base(filepath.Clean(backup))
		}
		sv.Finish(stepBackup, steps.OK, name)
	}
	sv.Finish(c.hooksStep(cmd), steps.OK, c.tilde(plan.Path))
	sv.End()
	if cmd == "uninstall" {
		c.endLine(sv, c.Msg.Text("cli.uninstall.done", "path", c.tilde(plan.Path)), "")
	}
	return ExitOK, true
}

func (c shared) hooksStep(cmd string) string {
	if cmd == "uninstall" {
		return stepHooksRemove
	}
	return stepHooksAdd
}

// initNext ends `zaslon init` with the command to run next.
func (c shared) initNext() {
	sv, err := c.stepView()
	if err != nil {
		return
	}
	c.endLine(sv, c.Msg.Text("cli.setup.init_next"), c.Msg.Text("cli.setup.init_next_command"))
}
