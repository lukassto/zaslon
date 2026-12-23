package policy

import (
	"fmt"

	"github.com/lukassto/zaslon/internal/blast"
)

// Rule judges one unit. The engine calls Evaluate for every unit and rule and
// reduces the outcomes, so a rule never needs to know about other rules.
type Rule interface {
	// ID is the stable, namespaced rule id, for example "git.force-push".
	ID() string
	// Evaluate returns the zero Outcome when the rule does not match.
	Evaluate(u *unit) Outcome
}

// Outcome is what a rule says about one unit. The zero value means no match.
type Outcome struct {
	Verdict     Verdict
	Why         string
	Intent      string
	Alternative string
	// Message and FixSuggestion are the optional agent-facing texts of the rule.
	Message       string
	FixSuggestion string
	// Blast is the measurement kind of the matched rule, empty for none.
	Blast string
	// Caps are the capabilities the matched rule observed, for taint gating.
	Caps []string
	// Locked outcomes cannot be lowered by a user allow.
	Locked bool
	// LockedAsk is set by the reduction of a unit when any matched rule that is
	// locked asks or denies, whichever rule won.
	LockedAsk bool
	// Override marks an explicit allow of a user policy.
	Override bool
	// RuleID is filled in by the engine.
	RuleID string
	// Refs are the decoy references behind a canary match, never values.
	Refs []string
	// Facts are the context facts the rule tested.
	Facts []ContextFact
	// Cmd is 1 plus the index in Analysis.Commands of the command a rule of a
	// whole shell line blames, 0 when it names none. A rule of a command unit
	// needs no Cmd: the unit is the command.
	Cmd int
	// Trigger names the part of a compound command line that the outcome
	// blames, filled in by the engine.
	Trigger Trigger
}

// atCommand marks an outcome of a whole-line rule with the command it blames.
func atCommand(o Outcome, index int) Outcome {
	o.Cmd = index + 1
	return o
}

func (o Outcome) matched() bool { return o.Verdict != "" }

// rank orders verdicts by strictness.
func rank(v Verdict) int {
	switch v {
	case Deny:
		return 3
	case Ask:
		return 2
	case Allow:
		return 1
	default:
		return 0
	}
}

// ruleMeta is the part every rule shares: its id, verdict, capabilities and
// compiled texts.
type ruleMeta struct {
	id       string
	verdict  Verdict
	caps     []string
	blast    string
	locked   bool
	override bool
	reason   Template
	intent   Template
	alt      Template
	message  Template
	fix      Template
	maxValue int
}

// ID implements [Rule].
func (r *ruleMeta) ID() string { return r.id }

// outcomeAs is [ruleMeta.outcome] with another verdict.
func (r *ruleMeta) outcomeAs(v Verdict, get func(string) string) Outcome {
	o := r.outcome(get)
	o.Verdict = v
	return o
}

// outcome builds the Outcome of a match. get supplies placeholder values.
func (r *ruleMeta) outcome(get func(string) string) Outcome {
	return Outcome{
		Verdict:       r.verdict,
		Why:           r.reason.render(get, r.maxValue),
		Intent:        r.intent.render(get, r.maxValue),
		Alternative:   r.alt.render(get, r.maxValue),
		Message:       r.message.render(get, r.maxValue),
		FixSuggestion: r.fix.render(get, r.maxValue),
		Blast:         r.blast,
		Caps:          r.caps,
		Locked:        r.locked,
		Override:      r.override,
	}
}

// newMeta compiles the common fields of a spec. placeholders are the names the
// rule type can fill.
func newMeta(spec *RuleSpec, d *deps, placeholders []string) (ruleMeta, error) {
	if !validVerdict(spec.Verdict) {
		return ruleMeta{}, fmt.Errorf("policy: rule %s: verdict must be allow, ask or deny, got %q", spec.ID, spec.Verdict)
	}
	if spec.Reason == "" {
		return ruleMeta{}, fmt.Errorf("policy: rule %s: reason is required", spec.ID)
	}
	if spec.Blast != "" && !blast.Valid(spec.Blast) {
		return ruleMeta{}, fmt.Errorf("policy: rule %s: unknown blast kind %q", spec.ID, spec.Blast)
	}
	m := ruleMeta{
		blast: spec.Blast, id: spec.ID, verdict: spec.Verdict, caps: spec.Caps, locked: spec.Locked,
		maxValue: d.cfg.Limits.MaxPlaceholderBytes,
	}
	for _, f := range []struct {
		name string
		raw  string
		dst  *Template
	}{
		{"reason", spec.Reason, &m.reason},
		{"intent", spec.Intent, &m.intent},
		{"alternative", spec.Alternative, &m.alt},
		{"message", spec.Message, &m.message},
		{"fix_suggestion", spec.FixSuggestion, &m.fix},
	} {
		t, err := parseTemplate(f.raw, placeholders)
		if err != nil {
			return ruleMeta{}, fmt.Errorf("policy: rule %s: %s: %w", spec.ID, f.name, err)
		}
		*f.dst = t
	}
	return m, nil
}

func validVerdict(v Verdict) bool { return v == Allow || v == Ask || v == Deny }
