package update

import (
	"context"
	"strings"
)

func (c *Command) run(ctx context.Context, args []string, out printer) error {
	fl, err := ParseFlags(args)
	if err != nil {
		return err
	}
	if fl.Help {
		out.say("update.usage")
		return nil
	}
	if err := refuseInAgentSession(c.cfg, c.deps.Env); err != nil {
		return err
	}
	if _, err := c.updater.Preflight(c.deps.Target, c.deps.ProjectDir); err != nil {
		return err
	}
	res, err := c.checker.Check(ctx, CheckOptions{Current: c.deps.CurrentVersion, Version: fl.Version})
	if err != nil {
		return err
	}
	if done, err := c.decide(res, fl, out); done || err != nil {
		return err
	}
	return c.install(ctx, res, fl, out)
}

// decide turns the comparison into "stop here" (true), an error, or "go on".
func (c *Command) decide(res CheckResult, fl Flags, out printer) (bool, error) {
	latest := res.Release.Version.String()
	cur := c.deps.CurrentVersion
	switch res.Relation {
	case RelationNewer:
		out.say("update.available", "current", cur, "latest", latest)
		return fl.CheckOnly, nil
	case RelationSame:
		out.say("update.up_to_date", "current", cur)
		return !fl.Force || fl.CheckOnly, nil
	case RelationOlder:
		if !fl.Force {
			return true, newErr(ErrDowngrade, "error.downgrade", "current", cur, "latest", latest)
		}
	case RelationUnknown:
		if !fl.Force {
			return true, newErr(ErrUnknownVersion, "error.unknown_version", "current", cur)
		}
	}
	return fl.CheckOnly, nil
}

func (c *Command) install(ctx context.Context, res CheckResult, fl Flags, out printer) error {
	plan, err := NewPlan(c.cfg, res.Release, c.deps.Platform)
	if err != nil {
		return err
	}
	out.say("update.plan", "archive", plan.Archive.Name, "version", plan.Release.Version.String())
	c.showNotes(plan.Release, out)
	if fl.DryRun {
		out.say("update.dry_run", "target", c.deps.Target)
		return nil
	}
	if fl.SkipAttestation {
		out.say("update.attestation_skipped")
	}
	if err := c.confirm(plan, fl, out); err != nil {
		return err
	}
	r, err := c.updater.Apply(ctx, plan, ApplyOptions{
		Target: c.deps.Target, ProjectDir: c.deps.ProjectDir, SkipAttestation: fl.SkipAttestation,
	})
	if err != nil {
		return err
	}
	c.reportChecks(r.Checks, out)
	out.say("update.done", "version", r.Version.String(), "target", r.Target, "backup", r.Backup)
	c.reportPost(r.Post, out)
	return nil
}

// reportChecks names exactly which checks passed and which were not run.
func (c *Command) reportChecks(k Checks, out printer) {
	if k.Attestation == attestationVerified {
		out.say("update.verified")
		return
	}
	out.say("update.verified_partial", "reason", c.deps.Text.Text(k.Reason))
}

// reportPost tells what the post-install check found. A failure that is new
// never gets here, it rolled the update back.
func (c *Command) reportPost(p PostResult, out printer) {
	switch {
	case !p.Ran:
	case len(p.Inherited) > 0:
		out.say("update.post_check_inherited", "ids", strings.Join(p.Inherited, ", "))
	case len(p.Warned) > 0:
		out.say("update.post_check_warn", "ids", strings.Join(p.Warned, ", "))
	default:
		out.say("update.post_check_ok")
	}
}

func (c *Command) showNotes(rel Release, out printer) {
	out.say("update.notes_header", "version", rel.Version.String())
	if rel.Notes == "" {
		out.say("update.notes_empty")
		return
	}
	out.raw(rel.Notes)
}

func (c *Command) confirm(plan Plan, fl Flags, out printer) error {
	if fl.Yes {
		return nil
	}
	if !c.deps.Prompter.Interactive() {
		return newErr(ErrNotInteractive, "error.not_interactive")
	}
	q := out.question("update.confirm", "version", plan.Release.Version.String(), "target", c.deps.Target)
	ok, err := c.deps.Prompter.Confirm(q)
	if err != nil {
		return newErr(err, "error.prompt_failed")
	}
	if !ok {
		return newErr(ErrNotConfirmed, "error.not_confirmed")
	}
	return nil
}
