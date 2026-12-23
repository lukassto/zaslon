package cli

import (
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/lukassto/zaslon/internal/app"
	"github.com/lukassto/zaslon/internal/approval"
	"github.com/lukassto/zaslon/internal/config"
	"github.com/lukassto/zaslon/internal/grant"
	"github.com/lukassto/zaslon/internal/policy"
	"github.com/lukassto/zaslon/internal/steps"
)

// commandSetting is the owner's switch of command grants.
const commandSetting = "grant.commands_enabled"

// addCommand is `grant add --command`: a grant that lowers an ask about a
// shell command. It exists only while the owner switched it on, and it asks the
// same questions as a path grant.
func (c grantCmd) addCommand(f grantFlags) int {
	cfg := c.guardConfig()
	if c.refuseAgent("grant", cfg) {
		return ExitFail
	}
	if !c.commandGrantsOn() {
		c.printf(c.Err, "cli.grant.err.commands_off", "setting", commandSetting)
		return ExitFail
	}
	svc, err := c.grantService(cfg)
	if err != nil {
		return c.fail(err)
	}
	req, sample, err := c.commandRequest(cfg, svc.Config, f)
	if err != nil {
		return c.failGrant(err, cfg, svc.Config)
	}
	plan, err := svc.PrepareCommand(req)
	if err != nil {
		return c.failGrant(err, cfg, svc.Config)
	}
	sv, err := c.grantView()
	if err != nil {
		return c.fail(err)
	}
	c.commandPreview(sv, svc.Config, plan, sample)
	pr := &ttyPrompter{s: c.shared}
	defer pr.close()
	if !c.confirmGrant(svc, &plan, pr) {
		return ExitFail
	}
	return c.commit(sv, svc, plan, cfg)
}

// commandRequest turns the flags into a request. The sample, the exact command
// or the sample that goes with a shape pattern, is judged by the engine: it
// must ask, under a rule that a grant may lower, and the rule it names is the
// one the grant gets.
func (c grantCmd) commandRequest(cfg config.Config, gc grant.Config, f grantFlags) (app.CommandGrantRequest, string, error) {
	dir := f.project
	if dir == "" {
		dir = c.projectDir()
	}
	req := app.CommandGrantRequest{Project: dir, Rule: f.rule, TTL: f.ttl, Forever: f.forever}
	command := strings.TrimSpace(f.command)
	sample := strings.TrimSpace(f.sample)
	if strings.HasPrefix(command, gc.Command.ShapeTool+" ") {
		pattern, err := gc.CheckShapePattern(command)
		if err != nil {
			return req, "", err
		}
		req.Pattern = pattern
	} else {
		req.Pattern, req.Exact, sample = command, true, command
		if why := c.exactProblem(cfg, command); why != "" {
			return req, "", &commandError{key: "cli.grant.err.exact." + why}
		}
	}
	if sample == "" {
		if req.Rule == "" {
			return req, "", &commandError{key: "cli.grant.err.no_sample"}
		}
		return req, "", nil
	}
	if err := c.checkSample(cfg, &req, sample, dir); err != nil {
		return req, "", err
	}
	return req, sample, nil
}

// checkSample judges the sample and fixes the rule of the request.
func (c grantCmd) checkSample(cfg config.Config, req *app.CommandGrantRequest, sample, dir string) error {
	ac, err := c.approvalConfig()
	if err != nil {
		return err
	}
	if !req.Exact {
		shape, ok := approval.NewShaper(ac).Shape(approval.Call{Tool: "Bash", Command: sample})
		if !ok || shape != req.Pattern {
			return &commandError{key: "cli.grant.err.sample_shape", args: []string{"shape", shape}}
		}
	}
	d, err := c.sampleDecision(cfg, sample, dir)
	if err != nil {
		return err
	}
	switch {
	case d.Verdict != policy.Ask:
		return &commandError{key: "cli.grant.err.sample_verdict", args: []string{"verdict", string(d.Verdict), "rule", d.RuleID}}
	case d.Locked:
		return &app.GrantRuleError{Rule: d.RuleID}
	case req.Rule != "" && req.Rule != d.RuleID:
		return &commandError{key: "cli.grant.err.sample_rule", args: []string{"rule", req.Rule, "asking", d.RuleID}}
	}
	req.Rule = d.RuleID
	return nil
}

// commandError is an error of the flags of `grant add --command` that names its
// own message.
type commandError struct {
	key  string
	args []string
}

func (e *commandError) Error() string { return e.key }

// commandGrantsOn reads the owner's switch from the files only, the way the
// hook does: an environment variable of the shell never turns it on.
func (s shared) commandGrantsOn() bool {
	res, err := config.Resolve(config.Sources{FS: s.FS, Path: s.configPath(), ManagedPath: s.Platform.ManagedConfig})
	return err == nil && res.Config.Grant.CommandsEnabled
}

// commandPreview shows what the grant allows, in words, before the question.
func (c grantCmd) commandPreview(sv *steps.View, gc grant.Config, plan app.GrantPlan, sample string) {
	c.header(sv, plan.Scope.Dir)
	what := c.Msg.Text("cli.grant.allows_shape")
	example := gc.PatternExample(plan.Pattern)
	if plan.Exact {
		what = c.Msg.Text("cli.grant.allows_exact", "command", plan.Pattern)
		example = plan.Pattern
	}
	rows := [][2]string{
		{c.Msg.Text("cli.grant.row.kind"), grant.KindCommand},
		{c.Msg.Text("cli.grant.row.project"), c.tilde(plan.Scope.Dir)},
		{c.Msg.Text("cli.grant.row.pattern"), plan.Pattern},
		{c.Msg.Text("cli.grant.row.allows"), what},
		{c.Msg.Text("cli.grant.row.example"), example},
		{c.Msg.Text("cli.grant.row.lowers"), plan.Rule},
		{c.Msg.Text("cli.grant.row.lifetime"), c.lifetimeText(plan)},
	}
	if sample != "" && sample != example {
		rows = append(rows[:5], append([][2]string{{c.Msg.Text("cli.grant.row.sample"), sample}}, rows[5:]...)...)
	}
	width := 0
	for _, r := range rows {
		width = max(width, utf8.RuneCountInString(r[0]))
	}
	for _, r := range rows {
		c.line(c.Out, sv.Row(steps.OK, r[0], r[1], width))
	}
	c.line(c.Out, "")
	c.printf(c.Out, "cli.grant.never")
	c.line(c.Out, "")
}

// failCommandGrant words the errors that only command grants have. It returns
// false for any other error.
func (c grantCmd) failCommandGrant(err error) bool {
	var pe *grant.PatternError
	var re *app.GrantRuleError
	var ce *commandError
	switch {
	case errors.As(err, &pe):
		c.printf(c.Err, "cli.grant.err.pattern."+pe.Reason, "pattern", pe.Pattern)
	case errors.As(err, &re):
		c.printf(c.Err, "cli.grant.err.rule", "rule", re.Rule)
	case errors.Is(err, app.ErrGrantNoRule):
		c.printf(c.Err, "cli.grant.err.no_sample")
	case errors.As(err, &ce):
		c.printf(c.Err, ce.key, ce.args...)
	default:
		return false
	}
	return true
}
