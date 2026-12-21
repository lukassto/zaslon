package app

import (
	"context"
	"strconv"
	"strings"

	"github.com/lukassto/zaslon/internal/hook"
	"github.com/lukassto/zaslon/internal/policy"
	"github.com/lukassto/zaslon/internal/taint"
	"github.com/lukassto/zaslon/internal/taint/provenance"
)

const (
	// ruleProvenance is the rule id of a verdict that value provenance raised.
	ruleProvenance = "zaslon.provenance"
	// reasonProvenance is the audit reason of a call that carried such a value.
	reasonProvenance = "provenance"
	// kindUnavailable stands for a provenance state that could not be read.
	kindUnavailable provenance.Kind = "unavailable"
)

// UserPrompt implements [hook.PromptObserver]: the values of the user's own
// text are not new. A failure is reported and costs nothing but extra alarms.
func (e *Evaluator) UserPrompt(_ context.Context, prompt string, in hook.Input) {
	if e.d.Provenance == nil || prompt == "" {
		return
	}
	e.report(e.d.Provenance.LearnPrompt(in.SessionID, prompt))
}

// recordProvenance remembers the values of an untrusted output. It returns a
// warning for the agent when that failed.
func (e *Evaluator) recordProvenance(in hook.Input) string {
	if e.d.Provenance == nil {
		return ""
	}
	err := e.d.Provenance.Record(in.SessionID, in.ToolName, in.ToolResponse, in.ToolInput)
	if err == nil {
		return ""
	}
	e.report(err)
	return e.d.Msg.Text("app.post.provenance_failed", "tool", in.ToolName)
}

// ApplyProvenance raises the verdict of a call that uses a value copied from
// untrusted output, and returns the hits for the audit log and `zaslon explain`. Only a session that is or was tainted is looked at: values are
// recorded from untrusted output only, and a human who cleared the taint ended
// it. A taint that decayed after a quiet period lowers the bar but not the
// evidence, so a value from the earlier output still raises an allow to ask.
func (e *Evaluator) ApplyProvenance(in hook.Input, call policy.Call, st taint.State, d policy.Decision) (policy.Decision, []provenance.Hit) {
	if e.d.Provenance == nil || !st.Tainted && st.DecayedAt.IsZero() {
		return d, nil
	}
	hits, err := e.d.Provenance.Check(in.SessionID, in.ToolName, call.ProjectDir, in.ToolInput)
	if err != nil {
		e.report(err)
		hits = []provenance.Hit{{Kind: kindUnavailable}} // fail closed: an unreadable record may hold a match
	}
	return e.Escalate(d, st, hits), hits
}

// Escalate applies the hits to a decision: allow becomes ask when a hit is of
// a kind that escalates, ask becomes deny in a tainted session. Deny stays.
func (e *Evaluator) Escalate(d policy.Decision, st taint.State, hits []provenance.Hit) policy.Decision {
	if len(hits) == 0 {
		return d
	}
	next := d.Verdict
	switch {
	case d.Verdict == policy.Allow && e.escalates(hits):
		next = policy.Ask
	case d.Verdict == policy.Ask && st.Tainted:
		next = policy.Deny
	}
	if next == d.Verdict {
		return d
	}
	d.Verdict, d.RuleID = next, ruleProvenance
	d.Reason = e.provenanceText(hits)
	d.Message = d.Reason
	d.FixSuggestion = e.d.Msg.Text("app.provenance.fix")
	d.Alternative = ""
	return d
}

func (e *Evaluator) escalates(hits []provenance.Hit) bool {
	for _, h := range hits {
		if h.Kind == kindUnavailable || e.d.Provenance.Escalates(h.Kind) {
			return true
		}
	}
	return false
}

// provenanceText names the type and the origin of the first hit, never the value.
func (e *Evaluator) provenanceText(hits []provenance.Hit) string {
	h := hits[0]
	if h.Kind == kindUnavailable {
		return e.d.Msg.Text("app.provenance.unavailable")
	}
	kind, seq := e.kindLabel(h.Kind), strconv.Itoa(h.Seq)
	if len(hits) > 1 {
		return e.d.Msg.Text("app.provenance.reason_many", "kind", kind, "tool", h.Tool, "seq", seq, "id", h.ID, "count", strconv.Itoa(len(hits)-1))
	}
	return e.d.Msg.Text("app.provenance.reason", "kind", kind, "tool", h.Tool, "seq", seq, "id", h.ID)
}

func (e *Evaluator) kindLabel(k provenance.Kind) string {
	m := e.d.Msg
	switch k {
	case provenance.KindURL:
		return m.Text("app.provenance.kind.url")
	case provenance.KindHost:
		return m.Text("app.provenance.kind.host")
	case provenance.KindIP:
		return m.Text("app.provenance.kind.ip")
	case provenance.KindEmail:
		return m.Text("app.provenance.kind.email")
	case provenance.KindPackage:
		return m.Text("app.provenance.kind.package")
	case provenance.KindCommand:
		return m.Text("app.provenance.kind.command")
	case provenance.KindPath:
		return m.Text("app.provenance.kind.path")
	}
	return string(k)
}

// ProvenanceText is the sentence for a set of hits, for `zaslon explain`.
func (e *Evaluator) ProvenanceText(hits []provenance.Hit) string {
	if len(hits) == 0 {
		return ""
	}
	return e.provenanceText(hits)
}

func provenanceReason(hits []provenance.Hit) string {
	if len(hits) == 0 {
		return ""
	}
	return reasonProvenance
}

// provenanceNote is the audit preview of the hits: codes and ids, no prose and no value.
func provenanceNote(hits []provenance.Hit) string {
	parts := make([]string, 0, len(hits))
	for _, h := range hits {
		parts = append(parts, string(h.Kind)+":"+h.Tool+"#"+strconv.Itoa(h.Seq)+":"+h.ID)
	}
	return strings.Join(parts, " ")
}

// trigger collects what caused the final decision, for the text the agent
// reads. The part of a compound command belongs to the policy rule that matched
// it: a later guard that replaced the rule leaves it out. Values are named by
// kind, place in the call and origin tool, never by their characters, because
// they came from untrusted content. The audit entry never gets either.
func (e *Evaluator) trigger(d policy.Decision, polRule string, pol policy.Trigger, hits []provenance.Hit) *hook.Trigger {
	t := &hook.Trigger{}
	if d.RuleID == polRule {
		t.Part, t.Parts, t.Segment = pol.Part, pol.Parts, pol.Segment
	}
	if d.RuleID == ruleProvenance {
		for _, h := range hits {
			if h.Kind != kindUnavailable {
				t.Values = append(t.Values, hook.TriggerValue{Kind: e.kindLabel(h.Kind), Nth: h.Nth, Origin: h.Tool})
			}
		}
	}
	if t.Segment == "" && len(t.Values) == 0 {
		return nil
	}
	return t
}
