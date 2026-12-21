package update

import (
	"context"
	"path/filepath"
	"strconv"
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
	if fl.Notes {
		return c.listNotes(ctx, fl, out)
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
		if fl.CheckOnly {
			out.say("update.available", "current", cur, "latest", latest)
		}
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
	sv := newStepView(out.w, c.deps.Text, c.look, c.deps.Clock, c.deps.Screen)
	c.showHeader(plan, sv, out)
	if fl.DryRun {
		out.say("update.dry_run", "target", c.deps.Target)
		return nil
	}
	if fl.SkipAttestation {
		out.say("update.attestation_skipped")
	}
	asked, err := c.confirm(fl, out)
	if err != nil {
		return err
	}
	if asked && c.deps.Screen.Rich {
		out.blank()
	}
	sv.Begin()
	// End gives the cursor back on every way out, a panic included.
	defer sv.End()
	r, err := c.updater.Apply(ctx, plan, ApplyOptions{
		Target: c.deps.Target, ProjectDir: c.deps.ProjectDir, SkipAttestation: fl.SkipAttestation, Report: sv,
	})
	if err != nil {
		sv.fail()
		sv.End()
		if c.deps.Screen.Rich {
			out.blank()
		}
		out.raw(sv.Failed(c.deps.Text.Text("update.not_updated", "current", c.deps.CurrentVersion)))
		if c.deps.Screen.Rich {
			out.blank()
		}
		return err
	}
	sv.Step(Step{Kind: StepInstall, Target: c.home(r.Target)})
	sv.End()
	out.raw(sv.Continuation(c.deps.Text.Text("update.backup_line", "backup", filepath.Base(r.Backup))))
	c.reportPost(r.Post, sv, out)
	if c.deps.Screen.Rich {
		out.blank()
	}
	return nil
}

// home shows the home directory of the person as ~.
func (c *Command) home(path string) string {
	h := c.deps.Screen.Home
	if h == "" {
		return path
	}
	if rest, ok := strings.CutPrefix(path, h+string(filepath.Separator)); ok {
		return "~" + string(filepath.Separator) + rest
	}
	return path
}

// showHeader tells which versions are involved and the facts the release
// metadata gives: its date and the size of the download. What is unknown is
// left out. A line with the counts of the notes follows when the notes can be
// read.
func (c *Command) showHeader(plan Plan, sv *stepView, out printer) {
	t := c.deps.Text
	var facts []string
	if p := plan.Release.Published; !p.IsZero() {
		facts = append(facts, p.UTC().Format(t.Text("update.date_layout")))
	}
	if plan.Archive.Size > 0 {
		facts = append(facts, formatMB(t, plan.Archive.Size))
	}
	joined := strings.Join(facts, t.Text("update.facts_sep"))
	kv := []string{"name", c.cfg.Assets.Project, "current", c.deps.CurrentVersion, "latest", plan.Release.Version.String()}
	if c.deps.Screen.Rich {
		c.richHeader(kv[1], plan, joined, sv, out)
	} else {
		plain := ""
		if joined != "" {
			plain = t.Text("update.facts_plain", "facts", joined)
		}
		out.say("update.header_plain", append(kv, "facts", plain)...)
	}
	if line := c.countsLine(plan.Release.Notes); line != "" {
		out.raw(sv.Dim(line))
		if c.deps.Screen.Rich {
			out.blank()
		}
	}
}

// richHeader is the Z mark with the versions and the facts beside it.
func (c *Command) richHeader(name string, plan Plan, facts string, sv *stepView, out printer) {
	t := c.deps.Text
	bold, dim, indent := sv.Bold, sv.Dim, c.look.Indent
	gap := t.Text("update.header_gap")
	out.blank()
	out.raw(indent + bold(t.Text("update.header_top")))
	out.raw(indent + bold(t.Text("update.header_mid")) + gap + name + " " + dim(c.deps.CurrentVersion) +
		t.Text("update.header_arrow") + bold(plan.Release.Version.String()))
	out.raw(strings.TrimRight(indent+bold(t.Text("update.header_bottom"))+gap+dim(facts), " "))
	out.blank()
}

// countsLine is "9 new, 4 fixed" and the hint where to read more. It is empty
// when the notes hold no entry, for example when their shape is not known.
func (c *Command) countsLine(notes string) string {
	s := SummarizeNotes(notes, c.cfg.Notes)
	t := c.deps.Text
	var parts []string
	if n := len(s.New); n > 0 {
		parts = append(parts, t.Text("update.counts_new", "count", strconv.Itoa(n)))
	}
	if n := len(s.Fixed); n > 0 {
		parts = append(parts, t.Text("update.counts_fixed", "count", strconv.Itoa(n)))
	}
	if len(parts) == 0 {
		return ""
	}
	return t.Text("update.counts_line", "counts", strings.Join(parts, t.Text("update.counts_sep")))
}

// listNotes is `--notes`: the short list of the release, nothing is installed.
func (c *Command) listNotes(ctx context.Context, fl Flags, out printer) error {
	res, err := c.checker.Check(ctx, CheckOptions{Current: c.deps.CurrentVersion, Version: fl.Version})
	if err != nil {
		return err
	}
	d := c.cfg.Notes
	width := c.deps.Screen.Width
	if width <= 0 {
		width = d.DefaultWidth
	}
	s := SummarizeNotes(res.Release.Notes, d)
	group := func(key string, entries []string) {
		if len(entries) == 0 {
			return
		}
		out.say(key)
		for _, e := range entries {
			out.raw(d.EntryIndent + ellipsize(e, width-len([]rune(d.EntryIndent)), d.Ellipsis))
		}
	}
	if s.Empty() {
		out.say("update.notes_none")
	}
	group("update.notes_new", s.New)
	group("update.notes_fixed", s.Fixed)
	if res.Release.PageURL != "" {
		out.say("update.notes_url", "url", res.Release.PageURL)
	}
	return nil
}

// reportPost tells what the post-install check found. A failure that is new
// never gets here, it rolled the update back. A clean check says nothing.
func (c *Command) reportPost(p PostResult, sv *stepView, out printer) {
	t := c.deps.Text
	var text string
	switch {
	case !p.Ran:
		return
	case len(p.Inherited) > 0:
		text = t.Text("update.post_inherited", "count", strconv.Itoa(len(p.Inherited)), "noun", c.noun(len(p.Inherited), "update.noun_failure_one", "update.noun_failure_many"),
			"ids", strings.Join(p.Inherited, ", "))
	case len(p.Warned) > 0:
		text = t.Text("update.post_warn", "count", strconv.Itoa(len(p.Warned)), "noun", c.noun(len(p.Warned), "update.noun_warning_one", "update.noun_warning_many"),
			"ids", strings.Join(p.Warned, ", "))
	default:
		return
	}
	if c.deps.Screen.Rich {
		out.blank()
	}
	out.raw(sv.Note(text, c.deps.Text.Text("update.post_command")))
}

func (c *Command) noun(n int, one, many string) string {
	if n == 1 {
		return c.deps.Text.Text(one)
	}
	return c.deps.Text.Text(many)
}

// confirm asks unless --yes was given, and reports whether it asked.
func (c *Command) confirm(fl Flags, out printer) (bool, error) {
	if fl.Yes {
		return false, nil
	}
	if !c.deps.Prompter.Interactive() {
		return false, newErr(ErrNotInteractive, "error.not_interactive")
	}
	q := out.question("update.confirm")
	ok, err := c.deps.Prompter.Confirm(q, true)
	if err != nil {
		return true, newErr(err, "error.prompt_failed")
	}
	if !ok {
		return true, newErr(ErrNotConfirmed, "error.not_confirmed")
	}
	return true, nil
}
