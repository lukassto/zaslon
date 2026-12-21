package cli

import (
	"bufio"
	"path/filepath"

	"github.com/lukassto/zaslon/internal/settings"
	"github.com/lukassto/zaslon/internal/steps"
)

// applyManaged writes the managed settings file, the system policy of this
// machine. The rules are stricter than for the other scopes because the file
// governs every user and the agent must never be able to run this.
//
// The command never asks for more rights than the process has: no sudo, no
// password prompt. It only writes when the directory is writable already, and
// otherwise prints what an administrator has to do. --yes does not replace
// the confirmation, it has to come from a person on the controlling terminal,
// not from stdin.
func (c shared) applyManaged(plan *settings.Plan, cmd string, sv *steps.View) (int, bool) {
	if err := c.SettingsFS.CanWrite(filepath.Dir(plan.Target)); err != nil {
		c.adminInstructions(plan, err)
		return ExitFail, false
	}
	if !c.confirmOnTTY(plan.Target) || !c.requireFactor(cmd+" managed") {
		return ExitFail, false
	}
	return c.write(plan, cmd, sv)
}

// adminInstructions tells an administrator how to apply the change by hand.
func (c shared) adminInstructions(plan *settings.Plan, cause error) {
	c.printf(c.Err, "cli.managed.cannot_write", "path", plan.Target, "error", cause.Error())
	c.printf(c.Err, "cli.managed.admin_steps", "path", plan.Target, "mode", plan.Mode.String())
	c.printf(c.Err, "cli.managed.content_header", "path", plan.Target)
	c.line(c.Err, string(plan.After))
	c.printf(c.Err, "cli.managed.content_end")
}

// confirmOnTTY asks on the controlling terminal. Without one it refuses.
func (c shared) confirmOnTTY(path string) bool {
	if c.Tty == nil {
		c.printf(c.Err, "cli.managed.need_tty")
		return false
	}
	tty, err := c.Tty()
	if err != nil {
		c.printf(c.Err, "cli.managed.need_tty")
		return false
	}
	defer func() { _ = tty.Close() }()
	c.printf(c.Out, "cli.managed.confirm", "path", path)
	line, _ := bufio.NewReader(tty).ReadString('\n')
	return c.accepted(line)
}
