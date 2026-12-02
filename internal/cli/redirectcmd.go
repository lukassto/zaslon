package cli

import (
	"context"
	"path/filepath"
	"strings"

	"github.com/lukassto/zaslon/internal/app"
	"github.com/lukassto/zaslon/internal/config"
	"github.com/lukassto/zaslon/internal/doctor"
	"github.com/lukassto/zaslon/internal/policy"
	"github.com/lukassto/zaslon/internal/taint"
)

const idRedirect = "zaslon.redirect"

// redirectSetting builds the redirect setting of a process from the config.
func (s shared) redirectSetting(c config.Config) (app.Redirect, error) {
	return app.NewRedirect(app.Redirect{
		Enabled: c.Redirect.Enabled, Rules: c.Redirect.Rules, AutoRun: c.Redirect.AutoRun,
		TrashDir: c.Redirect.TrashDir, Now: s.Now,
	})
}

// redirectChecks returns the doctor check for the redirect verdict, only when
// it is on: a rewrite changes what runs, so it is never reported as plain ok.
func (c doctorCmd) redirectChecks(cfg config.Config) []doctor.Check {
	if !cfg.Redirect.Enabled {
		return nil
	}
	return []doctor.Check{c.check(idRedirect, func(context.Context) doctor.Result {
		key := "zaslon.redirect.ask"
		if cfg.Redirect.AutoRun {
			key = "zaslon.redirect.run"
		}
		return c.result(doctor.Warn, key, "rules", strings.Join(cfg.Redirect.Rules, ", "), "trash", cfg.Redirect.TrashDir)
	})}
}

// explainRedirect prints the redirect of the deciding rule: what it would
// run, whether the config switches it on, and how the engine judges the
// rewritten command.
func (c explainCmd) explainRedirect(judge app.Judge, cfg config.Config, call policy.Call, d policy.Decision, st taint.State) {
	src, ok := judge.(app.RedirectSource)
	if !ok {
		return
	}
	spec, ok := src.RedirectSpec(d.RedirectRule)
	if !ok {
		return
	}
	setting, err := c.redirectSetting(cfg)
	state := c.Msg.Text("cli.explain.redirect_off")
	if err == nil && setting.Eligible(d.RedirectRule) {
		state = c.Msg.Text("cli.explain.redirect_on")
	}
	c.printf(c.Out, "cli.explain.redirect", "rule", d.RedirectRule, "note", spec.Note, "state", state)
	rw, err := src.Rewrite(d.RedirectRule, call, policy.RedirectEnv{
		ProjectDir: call.ProjectDir, Cwd: call.Cwd, TrashDir: trashPreview(call.ProjectDir, cfg.Redirect.TrashDir),
	})
	if err != nil {
		code := policy.RefuseVerify
		if re, ok := err.(*policy.RedirectError); ok { //nolint:errorlint // RedirectError is returned unwrapped
			code = re.Code
		}
		c.printf(c.Out, "cli.explain.redirect_refused", "why", c.refusalText(code))
		return
	}
	c.printf(c.Out, "cli.explain.redirect_command", "command", rw.Command)
	next := call
	next.Command = rw.Command
	if d2 := judge.Evaluate(next, st); d2.Verdict != policy.Allow {
		c.printf(c.Out, "cli.explain.redirect_rejected", "verdict", string(d2.Verdict), "rule", d2.RuleID)
	}
}

// trashPreview is the trash directory explain shows. It carries a fixed
// stamp, because explain never moves anything.
func trashPreview(project, dir string) string {
	return filepath.Join(project, dir, "<timestamp>")
}

// refusalText is the sentence for a refusal code of policy.Engine.Rewrite.
func (c explainCmd) refusalText(code string) string {
	keys := map[string]string{
		policy.RefuseNoSpec:   c.Msg.Text("redirect.refused.no_spec"),
		policy.RefuseShape:    c.Msg.Text("redirect.refused.shape"),
		policy.RefuseCompound: c.Msg.Text("redirect.refused.compound"),
		policy.RefuseDynamic:  c.Msg.Text("redirect.refused.dynamic"),
		policy.RefuseFlag:     c.Msg.Text("redirect.refused.flag"),
		policy.RefuseOperand:  c.Msg.Text("redirect.refused.operand"),
		policy.RefuseOutside:  c.Msg.Text("redirect.refused.outside"),
		policy.RefuseMissing:  c.Msg.Text("redirect.refused.missing"),
		policy.RefuseCollide:  c.Msg.Text("redirect.refused.collide"),
		policy.RefuseUnsafe:   c.Msg.Text("redirect.refused.unsafe"),
		policy.RefuseVerify:   c.Msg.Text("redirect.refused.verify"),
	}
	if t, ok := keys[code]; ok {
		return t
	}
	return keys[policy.RefuseVerify]
}
