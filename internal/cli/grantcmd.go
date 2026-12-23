package cli

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/lukassto/zaslon/internal/app"
	"github.com/lukassto/zaslon/internal/config"
	"github.com/lukassto/zaslon/internal/grant"
	"github.com/lukassto/zaslon/internal/steps"
	"github.com/lukassto/zaslon/internal/version"
)

const stepGrantWrite = "grant_write"

// grantCmd is `zaslon grant`: scoped, time-limited owner grants for repository
// files that the guard would otherwise ask or deny about. Creating one weakens
// the guard, so it refuses in an agent session and asks on the terminal.
type grantCmd struct{ shared }

func (c grantCmd) Run(_ context.Context, args []string) int {
	if len(args) == 0 {
		return c.usageError("cli.usage.grant", "")
	}
	switch args[0] {
	case "add":
		return c.add(args[1:])
	case "list":
		return c.list(args[1:])
	case "revoke":
		return c.revoke(args[1:])
	case "-h", "--help", "help":
		c.print(c.Out, "cli.usage.grant")
		return ExitOK
	}
	return c.usageError("cli.usage.grant", "")
}

// grantFlags are the flags of `grant add`.
type grantFlags struct {
	globs   []string
	under   string
	ttl     time.Duration
	forever bool
	// command, sample, rule and project belong to `grant add --command`.
	command, sample, rule, project string
}

// parseAdd reads the flags and the globs in any order, so the globs may come
// before the flags as in the usage text.
func (c grantCmd) parseAdd(args []string) (f grantFlags, done bool, code int) {
	fs := c.newFlags("grant add")
	fs.StringVar(&f.under, "under", "", "")
	fs.DurationVar(&f.ttl, "for", 0, "")
	fs.BoolVar(&f.forever, "forever", false, "")
	fs.StringVar(&f.command, "command", "", "")
	fs.StringVar(&f.sample, "sample", "", "")
	fs.StringVar(&f.rule, "rule", "", "")
	fs.StringVar(&f.project, "project", "", "")
	for {
		if d, code := c.parse(fs, args, "cli.usage.grant"); d {
			return f, true, code
		}
		if fs.NArg() == 0 {
			break
		}
		f.globs = append(f.globs, fs.Arg(0))
		args = fs.Args()[1:]
	}
	if f.command != "" {
		if f.under != "" || len(f.globs) > 0 {
			return f, true, c.usageError("cli.usage.grant", "")
		}
	} else if f.under == "" || len(f.globs) == 0 || f.sample != "" || f.rule != "" || f.project != "" {
		return f, true, c.usageError("cli.usage.grant", "")
	}
	if f.forever && f.ttl != 0 {
		return f, true, c.usageError("cli.usage.grant", c.Msg.Text("cli.grant.err.forever_and_for"))
	}
	return f, false, ExitOK
}

func (c grantCmd) add(args []string) int {
	f, done, code := c.parseAdd(args)
	if done {
		return code
	}
	if f.command != "" {
		return c.addCommand(f)
	}
	cfg := c.guardConfig()
	if c.refuseAgent("grant", cfg) {
		return ExitFail
	}
	svc, err := c.grantService(cfg)
	if err != nil {
		return c.fail(err)
	}
	plan, err := svc.Prepare(app.PathGrantRequest{Under: f.under, Globs: f.globs, TTL: f.ttl, Forever: f.forever})
	if err != nil {
		return c.failGrant(err, cfg, svc.Config)
	}
	sv, err := c.grantView()
	if err != nil {
		return c.fail(err)
	}
	c.grantPreview(sv, plan)
	pr := &ttyPrompter{s: c.shared}
	defer pr.close()
	if !c.confirmGrant(svc, &plan, pr) {
		return ExitFail
	}
	return c.commit(sv, svc, plan, cfg)
}

// confirmGrant is the question of the command. A forever grant gets the two
// questions of the service on the terminal, then the proof of presence; any
// other grant gets the usual yes and the same proof.
func (c grantCmd) confirmGrant(svc app.GrantService, plan *app.GrantPlan, pr *ttyPrompter) bool {
	detail := c.Msg.Text("cli.presence.text.grant", "globs", strings.Join(plan.Globs, " "), "scope", c.tilde(plan.Scope.Dir), "ttl", grantTTLText(*plan))
	confirm := "cli.grant.confirm"
	if plan.Kind == grant.KindCommand {
		detail = c.Msg.Text("cli.presence.text.grant_command", "pattern", plan.Pattern, "rule", plan.Rule, "scope", c.tilde(plan.Scope.Dir), "ttl", grantTTLText(*plan))
		confirm = "cli.grant.confirm_command"
	}
	if !plan.Forever {
		return c.ttyWeakenFor("grant", detail, confirm)
	}
	confirmed, err := svc.ConfirmForever(*plan, pr)
	switch {
	case errors.Is(err, app.ErrGrantNeedsTerminal):
		c.printf(c.Err, "cli.grant.err.no_terminal")
		return false
	case err != nil:
		c.printf(c.Err, "cli.grant.err.not_confirmed")
		return false
	}
	*plan = confirmed
	return c.requireFactor("grant", detail)
}

func (c grantCmd) commit(sv *steps.View, svc app.GrantService, plan app.GrantPlan, cfg config.Config) int {
	c.line(c.Out, "")
	sv.Begin()
	defer sv.End()
	g, err := svc.Commit(plan)
	if err != nil {
		sv.Fail(c.Msg.Text("cli.grant.step_failed"))
		sv.End()
		return c.failGrant(err, cfg, svc.Config)
	}
	sv.Finish(stepGrantWrite, steps.OK, g.ID)
	sv.End()
	c.line(c.Out, "")
	c.line(c.Out, sv.Tail(c.Msg.Text("cli.grant.created_id", "id", g.ID)+c.Msg.Text("cli.grant.created"), c.Msg.Text("cli.grant.created_command", "id", g.ID)))
	return ExitOK
}

// grantView is the step view of the command, with its one step.
func (c grantCmd) grantView() (*steps.View, error) {
	look, err := steps.DefaultConfig()
	if err != nil {
		return nil, err
	}
	list := []steps.Step{{
		ID: stepGrantWrite, Label: c.Msg.Text("cli.grant.step_write"),
		DoneLabel: c.Msg.Text("cli.grant.step_write_done"), Running: c.Msg.Text("cli.grant.step_write_running"),
	}}
	return steps.New(c.Out, look, clock{now: c.Now}, c.stepScreen(), steps.Options{Skipped: c.Msg.Text("cli.setup.skipped")}, list), nil
}

func (c grantCmd) header(sv *steps.View, path string) {
	title := c.Msg.Text("cli.grant.header", "version", version.Version)
	for _, l := range sv.Header(title, c.Msg.Text("cli.grant.header_detail", "path", c.tilde(path))) {
		c.line(c.Out, l)
	}
}

// grantPreview shows what the grant will allow before the person is asked.
func (c grantCmd) grantPreview(sv *steps.View, plan app.GrantPlan) {
	c.header(sv, plan.Scope.Dir)
	rows := [][2]string{
		{c.Msg.Text("cli.grant.row.scope"), c.tilde(plan.Scope.Dir)},
		{c.Msg.Text("cli.grant.row.globs"), strings.Join(plan.Globs, ", ")},
		{c.Msg.Text("cli.grant.row.relaxes"), strings.Join(plan.Rules, ", ")},
		{c.Msg.Text("cli.grant.row.lifetime"), c.lifetimeText(plan)},
	}
	width := 0
	for _, r := range rows {
		width = max(width, utf8.RuneCountInString(r[0]))
	}
	for _, r := range rows {
		c.line(c.Out, sv.Row(steps.OK, r[0], r[1], width))
	}
	c.line(c.Out, "")
}

func (c grantCmd) lifetimeText(plan app.GrantPlan) string {
	if plan.Forever {
		return c.Msg.Text("cli.grant.lifetime_forever")
	}
	return c.Msg.Text("cli.grant.lifetime", "ttl", grantTTLText(plan), "until", c.Now().UTC().Add(plan.TTL).Format("2006-01-02 15:04"))
}

func grantTTLText(plan app.GrantPlan) string {
	if plan.Forever {
		return "no expiry"
	}
	return shortDuration(plan.TTL)
}

func (c grantCmd) list(args []string) int {
	fs := c.newFlags("grant list")
	if done, code := c.parse(fs, args, "cli.usage.grant"); done {
		return code
	}
	if fs.NArg() != 0 {
		return c.usageError("cli.usage.grant", "")
	}
	cfg := c.guardConfig()
	svc, err := c.grantService(cfg)
	if err != nil {
		return c.fail(err)
	}
	list, pruned, err := svc.List()
	if err != nil {
		return c.failGrant(err, cfg, svc.Config)
	}
	sv, err := c.grantView()
	if err != nil {
		return c.fail(err)
	}
	c.header(sv, c.grantPath(cfg, svc.Config))
	if len(list) == 0 {
		c.printf(c.Out, "cli.grant.none")
	}
	width := 0
	for _, g := range list {
		width = max(width, utf8.RuneCountInString(g.ID))
	}
	for _, g := range list {
		c.grantRows(sv, g, width)
	}
	if pruned > 0 {
		c.printf(c.Out, "cli.grant.pruned", "count", itoa(pruned))
	}
	return ExitOK
}

func (c grantCmd) grantRows(sv *steps.View, g grant.Grant, width int) {
	expires := c.Msg.Text("cli.grant.expires_never")
	if !g.Forever {
		expires = c.Msg.Text("cli.grant.expires_at", "at", g.Expires)
	}
	kind := c.Msg.Text("cli.grant.kind_path")
	detail := c.Msg.Text("cli.grant.row_globs", "globs", strings.Join(g.Globs, ", "))
	if g.IsCommand() {
		kind = c.Msg.Text("cli.grant.kind_command")
		detail = c.Msg.Text("cli.grant.row_pattern", "pattern", g.Pattern)
		if g.Exact {
			detail = c.Msg.Text("cli.grant.row_exact", "command", g.Pattern)
		}
		if !c.commandGrantsOn() {
			expires += c.Msg.Text("cli.grant.ignored_off", "setting", commandSetting)
		}
	}
	c.line(c.Out, sv.Row(steps.OK, g.ID, c.Msg.Text("cli.grant.row_kind", "kind", kind, "scope", c.tilde(g.Scope.Dir)), width))
	c.line(c.Out, sv.Tail(detail, ""))
	c.line(c.Out, sv.Tail(c.Msg.Text("cli.grant.row_meta", "rules", strings.Join(g.Rules, ", "), "expires", expires, "created", g.Created), ""))
}

func (c grantCmd) revoke(args []string) int {
	fs := c.newFlags("grant revoke")
	if done, code := c.parse(fs, args, "cli.usage.grant"); done {
		return code
	}
	if fs.NArg() != 1 {
		return c.usageError("cli.usage.grant", "")
	}
	cfg := c.guardConfig()
	svc, err := c.grantService(cfg)
	if err != nil {
		return c.fail(err)
	}
	if _, err := svc.Revoke(fs.Arg(0)); err != nil {
		if errors.Is(err, grant.ErrNotFound) {
			c.printf(c.Err, "cli.grant.err.not_found", "id", fs.Arg(0))
			return ExitFail
		}
		return c.failGrant(err, cfg, svc.Config)
	}
	c.printf(c.Out, "cli.grant.revoked", "id", fs.Arg(0))
	return ExitOK
}

// failGrant words an error of the service and returns the exit code.
func (c grantCmd) failGrant(err error, cfg config.Config, gc grant.Config) int {
	var se *grant.ScopeError
	var ge *grant.GlobError
	var ee *grant.ExpiryError
	if c.failCommandGrant(err) {
		return ExitFail
	}
	switch {
	case errors.As(err, &se):
		c.printf(c.Err, "cli.grant.err.scope."+se.Reason, "path", c.tilde(se.Path))
	case errors.As(err, &ge):
		c.printf(c.Err, "cli.grant.err.glob."+ge.Reason, "glob", ge.Glob)
	case errors.As(err, &ee):
		c.printf(c.Err, "cli.grant.err.expiry", "min", ee.Min.String(), "max", ee.Max.String())
	case errors.Is(err, grant.ErrCorrupt):
		c.printf(c.Err, "cli.grant.err.corrupt", "path", c.grantPath(cfg, gc))
	case errors.Is(err, grant.ErrFull):
		c.printf(c.Err, "cli.grant.err.full")
	default:
		return c.fail(err)
	}
	return ExitFail
}
