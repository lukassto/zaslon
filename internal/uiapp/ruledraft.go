package uiapp

import (
	"context"
	"slices"
	"strings"

	"github.com/lukassto/zaslon/internal/approval"
	"github.com/lukassto/zaslon/internal/messages"
	"github.com/lukassto/zaslon/internal/policy"
	"github.com/lukassto/zaslon/internal/uiapi"
)

// globMeta are the characters that would turn a project directory into a
// pattern that covers more than the directory.
const globMeta = "*?[]{}"

// draftTexts words the intent and the reason of a draft. Each key is spelled
// out in a call, so that the catalogue test finds every use.
func draftTexts(msg messages.Messages, verdict, what string) (intent, reason string) {
	switch verdict {
	case uiapi.VerdictAllow:
		return msg.Text("ui.draft.intent.allow", "what", what), msg.Text("ui.draft.reason.allow")
	case uiapi.VerdictDeny:
		return msg.Text("ui.draft.intent.deny", "what", what), msg.Text("ui.draft.reason.deny", "what", what)
	}
	return msg.Text("ui.draft.intent.ask", "what", what), msg.Text("ui.draft.reason.ask", "what", what)
}

// RuleFromEvent drafts a rule for one recorded call. It reads the event and
// the user policy file and writes nothing: the page puts the block into its
// editor, where validation, try, replay and the confirmed save apply.
func (b *Backend) RuleFromEvent(ctx context.Context, in uiapi.RuleFromEventRequest) (uiapi.RuleFromEvent, error) {
	cfg := b.cfg.RuleDraft
	for kind, v := range map[string]struct {
		got  string
		list []string
	}{"verdict": {in.Verdict, cfg.Verdicts}, "scope": {in.Scope, cfg.Scopes}} {
		if v.got != "" && !slices.Contains(v.list, v.got) {
			return uiapi.RuleFromEvent{}, uiapi.Fail(uiapi.CodeBadRequest, "unknown "+kind)
		}
	}
	if in.Width != "" && !slices.Contains(cfg.Widths, in.Width) {
		return uiapi.RuleFromEvent{}, uiapi.Fail(uiapi.CodeBadRequest, "unknown width")
	}
	ev, err := b.deps.Index.Event(ctx, in.Event)
	if err != nil {
		return uiapi.RuleFromEvent{}, b.wrap(err)
	}
	if ev.Event != "pre" || ev.Tool == "" {
		return uiapi.RuleFromEvent{}, uiapi.Fail(uiapi.CodeBadRequest, "only the record of a tool call can be made into a rule")
	}
	pf, _ := b.PolicyFile(ctx)
	d := b.newDraft(ctx, ev, pf.Text)
	return d.build(in), nil
}

// draft is one call on its way to a rule.
type draft struct {
	b        *Backend
	ev       uiapi.Event
	msg      messages.Messages
	existing string
	shell    bool
	shape    string
	call     callShape
	callOK   bool
	// noAllow says the call must stay at its verdict, whatever the draft says.
	noAllow bool
}

func (b *Backend) newDraft(ctx context.Context, ev uiapi.Event, policyText string) *draft {
	d := &draft{b: b, ev: ev, msg: b.msgFor(ctx), existing: policyText}
	d.shell = ev.Tool == "Bash" || slices.Contains(b.deps.ApprovalCfg.Shape.ShellTools, ev.Tool)
	d.shape = ev.Shape
	if d.shell {
		if d.shape == "" && ev.Preview != "" {
			// The preview is already redacted. The shaper also drops what
			// still looks like a secret, and keeps no operand.
			d.shape, _ = approval.NewShaper(b.deps.ApprovalCfg).Shape(approval.Call{Tool: ev.Tool, Command: ev.Preview})
		}
		d.call, d.callOK = parseShape(d.shape)
	}
	d.noAllow = d.guarded()
	return d
}

// guarded says that the call may reach the guard or its files, or was stopped
// by a rule that no allow can lower. The checks are those of an approval.
func (d *draft) guarded() bool {
	cfg := d.b.deps.ApprovalCfg
	foot := approval.Footprint{Commands: []string{d.call.Program}, Texts: slices.Concat(d.call.Words, d.call.Flags)}
	foot.GuardRule = d.ev.Rule != "" && !cfg.Eligible(d.ev.Rule)
	if cfg.TouchesGuard(foot) {
		return true
	}
	rules, err := policy.ListRules(nil)
	if err != nil {
		// Without the list nothing proves the rule is not locked.
		return true
	}
	return slices.ContainsFunc(rules, func(r policy.RuleSummary) bool { return r.ID == d.ev.Rule && r.Locked })
}

// verdicts lists the verdicts a person may pick for the call.
func (d *draft) verdicts() []string {
	cfg := d.b.cfg.RuleDraft
	var out []string
	for _, v := range cfg.Verdicts {
		switch {
		case d.ev.Verdict == uiapi.VerdictDeny && v != uiapi.VerdictDeny:
		case v == uiapi.VerdictAllow && d.noAllow:
		default:
			out = append(out, v)
		}
	}
	return out
}

// scopes lists where the rule can apply.
func (d *draft) scopes() []string {
	var out []string
	for _, s := range d.b.cfg.RuleDraft.Scopes {
		if s != "project" || d.ev.Project != "" {
			out = append(out, s)
		}
	}
	return out
}

func (d *draft) build(in uiapi.RuleFromEventRequest) uiapi.RuleFromEvent {
	cfg := d.b.cfg.RuleDraft
	out := uiapi.RuleFromEvent{
		Event: d.ev.ID, Tool: d.ev.Tool, Shape: d.shape, Project: d.ev.Project,
		Verdicts: d.verdicts(), Scopes: d.scopes(), Widths: []string{},
		Verdict: orDefault(in.Verdict, orDefault(cfg.DefaultVerdict[d.ev.Verdict], cfg.DefaultVerdict[uiapi.VerdictAsk])), Scope: orDefault(in.Scope, d.scopes()[0]),
	}
	matches, why := d.matches()
	for _, m := range matches {
		out.Widths = append(out.Widths, m.Width)
	}
	out.Refusal = orDefault(why, d.refusal(out))
	if out.Refusal != "" || len(matches) == 0 {
		return out
	}
	m := matches[max(0, slices.Index(out.Widths, in.Width))]
	out.Width = m.Width
	d.fill(&out, m)
	return out
}

// matches returns the widths the call offers, or the words why it offers none.
func (d *draft) matches() ([]match, string) {
	cfg := d.b.cfg.RuleDraft
	switch {
	case d.shell && d.callOK:
		return d.call.matches(cfg.Widths), ""
	case d.shell && d.shape == "":
		return nil, d.msg.Text("ui.draft.refuse.no_shape")
	case d.shell:
		return nil, d.msg.Text("ui.draft.refuse.program")
	case cfg.ToolExamples[d.ev.Tool] != "":
		return []match{{Width: "program", Program: d.ev.Tool}}, ""
	}
	return nil, d.msg.Text("ui.draft.refuse.tool", "tool", d.ev.Tool)
}

// refusal says why the choices cannot become a rule, empty when they can.
func (d *draft) refusal(out uiapi.RuleFromEvent) string {
	if out.Scope == "project" && (d.ev.Project == "" || strings.ContainsAny(d.ev.Project, globMeta)) {
		return d.msg.Text("ui.draft.refuse.project")
	}
	if out.Verdict != uiapi.VerdictAllow {
		if d.ev.Verdict == uiapi.VerdictDeny && out.Verdict != uiapi.VerdictDeny {
			return d.msg.Text("ui.draft.refuse.deny")
		}
		return ""
	}
	return d.allowRefusal()
}

// allowRefusal says why an allow cannot be drafted for the call, empty when it can.
func (d *draft) allowRefusal() string {
	switch {
	case d.noAllow:
		return d.msg.Text("ui.draft.refuse.guard")
	case d.ev.Verdict == uiapi.VerdictDeny:
		return d.msg.Text("ui.draft.refuse.deny")
	case !d.shell:
		return d.msg.Text("ui.draft.refuse.allow_tool", "tool", d.ev.Tool)
	case d.call.Exact == nil:
		return d.msg.Text("ui.draft.refuse.allow_open")
	}
	return ""
}

// fill writes the id, the texts and the block of an accepted draft.
func (d *draft) fill(out *uiapi.RuleFromEvent, m match) {
	cfg := d.b.cfg.RuleDraft
	blk := draftBlock{Verdict: out.Verdict}
	var what string
	var parts []string
	switch {
	case !d.shell:
		blk.Tool = d.ev.Tool
		what = d.msg.Text("ui.draft.what.tool", "tool", d.ev.Tool)
		parts = []string{d.ev.Tool}
		blk.MatchExample = d.ev.Tool + ":" + cfg.ToolExamples[d.ev.Tool]
		other := otherKey(cfg.ToolExamples, d.ev.Tool)
		blk.NotMatchExample = other + ":" + cfg.ToolExamples[other]
	case out.Verdict == uiapi.VerdictAllow:
		blk.Exact = d.call.Exact
		what = strings.Join(d.call.Exact, " ")
		parts = d.call.Exact
		blk.MatchExample = what
		blk.NotMatchExample = what + " " + cfg.ExtraArgument
	default:
		blk.Match = m
		what = m.command()
		parts = slices.Concat([]string{m.Program}, m.Words, m.Flags)
		blk.MatchExample = what
		blk.NotMatchExample = notMatchOf(m, cfg.OtherWord, cfg.OtherPrograms)
	}
	if out.Scope == "project" {
		blk.Project, blk.Outside = d.ev.Project, d.ev.Project+cfg.OutsideSuffix
	}
	verb := out.Verdict
	blk.Intent, blk.Reason = draftTexts(d.msg, verb, what)
	blk.ID = ruleID(cfg.IDPrefix, cfg.IDMaxBytes, verb, parts, d.existing)
	out.RuleID, out.Match, out.Intent, out.Reason, out.Block = blk.ID, what, blk.Intent, blk.Reason, blk.render()
}

// otherKey returns the first tool name of the table, in sorted order, that is
// not name.
func otherKey(m map[string]string, name string) string {
	keys := make([]string, 0, len(m))
	for k := range m {
		if k != name {
			keys = append(keys, k)
		}
	}
	slices.Sort(keys)
	return keys[0]
}
