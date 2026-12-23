package cli

import (
	"context"
	"errors"
	"time"

	"github.com/lukassto/zaslon/internal/app"
	"github.com/lukassto/zaslon/internal/approval"
	"github.com/lukassto/zaslon/internal/config"
	"github.com/lukassto/zaslon/internal/hook"
	"github.com/lukassto/zaslon/internal/policy"
	"github.com/lukassto/zaslon/internal/taint"
)

// allowCmd is `zaslon allow`: typed, expiring approvals and scoped releases of
// a directory or a session. Creating and extending one weakens the guard, so
// both refuse in an agent session and ask on the terminal. Listing, revoking
// and pruning only remove or show.
type allowCmd struct{ shared }

type allowFlags struct {
	rule, pack, command, shape, project string
	expires                             time.Duration
	remote                              bool
	release                             releaseFlags
}

func (c allowCmd) Run(_ context.Context, args []string) int {
	if len(args) > 0 {
		switch args[0] {
		case "list":
			return c.list(args[1:])
		case "revoke":
			return c.revoke(args[1:])
		case "prune":
			return c.prune(args[1:])
		case "extend":
			return c.extend(args[1:])
		}
	}
	return c.create(args)
}

// allowSetup is what every subcommand needs.
type allowSetup struct {
	cfg   config.Config
	ac    approval.Config
	store *approval.Store
}

func (c allowCmd) setup() (allowSetup, error) {
	res, err := c.resolve(nil)
	if err != nil {
		return allowSetup{}, err
	}
	ac, err := c.approvalConfig()
	if err != nil {
		return allowSetup{}, err
	}
	store, err := c.approvalStore(res.Config, ac)
	if err != nil {
		return allowSetup{}, err
	}
	return allowSetup{res.Config, ac, store}, nil
}

// createFlags parses the flags of `allow`. done says the command ends with code.
func (c allowCmd) createFlags(args []string) (f allowFlags, done bool, code int) {
	fs := c.newFlags("allow")
	fs.StringVar(&f.rule, "rule", "", "")
	fs.StringVar(&f.pack, "pack", "", "")
	fs.StringVar(&f.command, "command", "", "")
	fs.StringVar(&f.shape, "shape", "", "")
	fs.StringVar(&f.project, "project", "", "")
	fs.DurationVar(&f.expires, "expires", 0, "")
	fs.BoolVar(&f.remote, "remote", false, "")
	fs.StringVar(&f.release.dir, "dir", "", "")
	fs.StringVar(&f.release.session, "session", "", "")
	fs.DurationVar(&f.release.lifetime, "for", 0, "")
	fs.BoolVar(&f.release.subagents, "subagents", false, "")
	fs.BoolVar(&f.release.uiConfirmed, "ui-confirmed", false, "")
	fs.IntVar(&f.release.graceFd, "grace-fd", 0, "")
	if done, code := c.parse(fs, args, "cli.usage.allow"); done {
		return f, true, code
	}
	if fs.NArg() > 0 || !f.validRelease() {
		return f, true, c.usageError("cli.usage.allow", "")
	}
	if !f.release.on() && ((f.command == "") == (f.shape == "") || (f.rule != "" && f.pack != "")) {
		return f, true, c.usageError("cli.usage.allow", "")
	}
	return f, false, ExitOK
}

func (c allowCmd) create(args []string) int {
	f, done, code := c.createFlags(args)
	if done {
		return code
	}
	su, err := c.setup()
	if err != nil {
		return c.fail(err)
	}
	if f.release.on() {
		return c.createRelease(su, f)
	}
	if c.refuseAgent("allow", su.cfg) {
		return ExitFail
	}
	n, err := c.newApproval(su.cfg, su.ac, f)
	if err != nil {
		return c.fail(err)
	}
	c.printf(c.Out, "cli.allow.preview", "scope", n.Scope.Kind+" "+n.Scope.Value, "shape", n.Shape,
		"project", projectText(n.Project), "expires", ttlText(n.TTL, su.ac))
	if !c.ttyWeakenFor("allow", c.Msg.Text("cli.presence.text.allow", "scope", n.Scope.Kind+" "+n.Scope.Value, "shape", n.Shape), "cli.allow.confirm") {
		return ExitFail
	}
	a, err := su.store.Add(n, c.Now())
	if err != nil {
		return c.fail(err)
	}
	c.printf(c.Out, "cli.allow.created", "id", a.ID, "expires", a.Expires)
	return ExitOK
}

// allowRowKey picks the message of a row of `allow list`. A learned approval
// says so, and says when the rules changed under it and it no longer applies.
func allowRowKey(a approval.Approval, active bool, basis string) string {
	switch {
	case !active:
		return "cli.allow.row_expired"
	case a.Kind == approval.KindLearned && a.Basis != basis:
		return "cli.allow.row_learned_stale"
	case a.Kind == approval.KindLearned:
		return "cli.allow.row_learned"
	}
	return "cli.allow.row"
}

func ttlText(d time.Duration, ac approval.Config) string {
	if d == 0 {
		d = ac.Expiry.Default
	}
	return d.String()
}

func projectText(p approval.Project) string {
	if p.Path != "" {
		return p.Path
	}
	return "git remote " + p.Remote
}

// newApproval turns the flags into an approval request. With --command the
// engine decides which rule asks, so a person cannot approve a call that is
// not an ask or name the wrong rule.
func (c allowCmd) newApproval(cfg config.Config, ac approval.Config, f allowFlags) (approval.NewApproval, error) {
	n := approval.NewApproval{Shape: f.shape, TTL: f.expires}
	dir := f.project
	if dir == "" {
		dir = c.projectDir()
	}
	var err error
	if n.Project, err = c.projectOf(dir, f.remote); err != nil {
		return n, err
	}
	rule := f.rule
	if f.command != "" {
		var asking string
		if asking, n.Shape, err = c.askingRule(cfg, ac, f.command, dir); err != nil {
			return n, err
		}
		if rule == "" {
			rule = asking
		}
		if f.pack == "" && rule != asking {
			return n, errors.New("the command is stopped by " + asking + ", not " + rule)
		}
	}
	if n.Scope, err = scopeOf(f.pack, rule); err != nil {
		return n, err
	}
	return n, nil
}

func scopeOf(pack, rule string) (approval.Scope, error) {
	switch {
	case pack != "":
		return approval.Scope{Kind: approval.KindPack, Value: pack}, nil
	case rule != "":
		return approval.Scope{Kind: approval.KindRule, Value: rule}, nil
	}
	return approval.Scope{}, errors.New("name a rule with --rule or --pack")
}

// projectOf is the project scope: the directory, or its git remote.
func (c allowCmd) projectOf(dir string, remote bool) (approval.Project, error) {
	if !remote {
		return approval.Project{Path: dir}, nil
	}
	r := approval.RemoteOf(c.FS, dir)
	if r == "" {
		return approval.Project{}, errors.New("the project has no git remote origin")
	}
	return approval.Project{Remote: r}, nil
}

// askingRule evaluates the command as an untainted Bash call and returns the
// rule that asks and the shape of the command.
func (c allowCmd) askingRule(cfg config.Config, ac approval.Config, command, dir string) (rule, shape string, err error) {
	shape, ok := approval.NewShaper(ac).Shape(approval.Call{Tool: "Bash", Command: command})
	if !ok {
		return "", "", errors.New("the command is not one plain command, so it has no shape to approve")
	}
	d, err := c.sampleDecision(cfg, command, dir)
	if err != nil {
		return "", "", err
	}
	if d.Verdict != policy.Ask {
		return "", "", errors.New("the command gets the verdict " + string(d.Verdict) + " (" + d.RuleID + "), an approval only lowers an ask")
	}
	if !ac.Eligible(d.RuleID) {
		return "", "", errors.New(d.RuleID + " is a guard rule and cannot be approved")
	}
	return d.RuleID, shape, nil
}

// sampleDecision is the verdict the engine gives a command as an untainted Bash
// call in a project directory.
func (s shared) sampleDecision(cfg config.Config, command, dir string) (policy.Decision, error) {
	judge, err := s.engine(cfg, false)
	if err != nil {
		return policy.Decision{}, err
	}
	call := app.BuildCall(hook.Input{HookEventName: hook.EventPreToolUse, ToolName: "Bash", ToolInput: map[string]any{"command": command}, Cwd: dir, SessionID: "allow"},
		app.CallContext{Home: s.Platform.Home, ProjectDir: dir})
	return judge.Evaluate(call, taint.State{}), nil
}

func (c allowCmd) list(args []string) int {
	fs := c.newFlags("allow list")
	all := fs.Bool("all", false, "")
	if done, code := c.parse(fs, args, "cli.usage.allow"); done {
		return code
	}
	su, err := c.setup()
	if err != nil {
		return c.fail(err)
	}
	list, err := su.store.List()
	if err != nil {
		return c.fail(err)
	}
	shown := 0
	basis := c.rulesBasis(su.cfg)
	status := c.probationStatus(su, list)
	for _, a := range list {
		active := a.Active(c.Now())
		if !active && !*all {
			continue
		}
		if a.Kind == approval.KindRelease && a.Release != nil {
			c.releaseRow(a, active)
		} else {
			key := allowRowKey(a, active, basis)
			c.printf(c.Out, key, "id", a.ID, "expires", a.Expires, "scope", a.Scope.Kind+" "+a.Scope.Value, "shape", a.Shape, "project", projectText(a.Project))
		}
		c.probationRow(status[a.ID])
		shown++
	}
	shown += c.classRows(su.cfg)
	if shown == 0 {
		c.printf(c.Out, "cli.allow.none")
	}
	return ExitOK
}

func (c allowCmd) revoke(args []string) int {
	fs := c.newFlags("allow revoke")
	if done, code := c.parse(fs, args, "cli.usage.allow"); done {
		return code
	}
	if fs.NArg() != 1 {
		return c.usageError("cli.usage.allow", "")
	}
	su, err := c.setup()
	if err != nil {
		return c.fail(err)
	}
	if err := su.store.Revoke(fs.Arg(0)); err != nil {
		if errors.Is(err, approval.ErrNotFound) {
			return c.revokeClass(su.cfg, fs.Arg(0))
		}
		return c.fail(err)
	}
	c.printf(c.Out, "cli.allow.revoked", "id", fs.Arg(0))
	return ExitOK
}

func (c allowCmd) prune(args []string) int {
	fs := c.newFlags("allow prune")
	if done, code := c.parse(fs, args, "cli.usage.allow"); done {
		return code
	}
	if fs.NArg() != 0 {
		return c.usageError("cli.usage.allow", "")
	}
	su, err := c.setup()
	if err != nil {
		return c.fail(err)
	}
	n, err := su.store.Prune(c.Now())
	if err != nil {
		return c.fail(err)
	}
	c.compactProbation(su)
	c.printf(c.Out, "cli.allow.pruned", "count", itoa(n))
	return ExitOK
}

func (c allowCmd) extend(args []string) int {
	fs := c.newFlags("allow extend")
	expires := fs.Duration("expires", 0, "")
	if done, code := c.parse(fs, extendArgs(args), "cli.usage.allow"); done {
		return code
	}
	if fs.NArg() != 1 {
		return c.usageError("cli.usage.allow", "")
	}
	su, err := c.setup()
	if err != nil {
		return c.fail(err)
	}
	if c.refuseAgent("allow", su.cfg) {
		return ExitFail
	}
	c.printf(c.Out, "cli.allow.extend_preview", "id", fs.Arg(0), "expires", ttlText(*expires, su.ac))
	if !c.ttyWeaken("allow", "cli.allow.confirm") {
		return ExitFail
	}
	a, err := su.store.Extend(fs.Arg(0), *expires, c.Now())
	if err != nil {
		return c.fail(err)
	}
	c.printf(c.Out, "cli.allow.extended", "id", a.ID, "expires", a.Expires)
	return ExitOK
}

// extendArgs moves the id in front of the flags: the flag package stops at
// the first argument that is not a flag, and `allow extend ID --expires 2h`
// is the natural way to write it.
func extendArgs(args []string) []string {
	if len(args) > 0 && len(args[0]) > 0 && args[0][0] != '-' {
		return append(args[1:len(args):len(args)], args[0])
	}
	return args
}
