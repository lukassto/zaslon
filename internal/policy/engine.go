package policy

import (
	"github.com/lukassto/zaslon/internal/ctxfacts"
	"github.com/lukassto/zaslon/internal/taint"
)

// RuleTaintGate is the id of the step that raises a verdict because the
// session saw untrusted content. It appears in the trace of the decision.
const RuleTaintGate = "taint.gate"

// Rule ids the engine itself reports. They are identifiers, not wording.
const (
	idDefaultAllow = "default.allow"
	idInternal     = "engine.internal"
	idTaintGate    = RuleTaintGate
	idPolicy       = "policy.project"
)

// Engine evaluates calls against the built-in packs and the policy files. It
// is immutable after [New] and safe for concurrent use.
type Engine struct {
	cfg     *Config
	rules   []Rule
	fs      FileSystem
	getenv  func(string) string
	targets *targetModel
	access  *accessData
	creds   Credentials
	shell   ShellAnalyzer
	canary  CanaryChecker
	context ctxfacts.Provider
	fold    bool
	taintAt taint.Tier
	// content reads what a call writes into manifests and registry files.
	content *contentSet
	gated   map[string]struct{}
	// notes explain layers that were not applied, for every Trace.
	notes []string
	// files are the policy files that were looked at, in load order.
	files []FileInfo
	// monitor collects the "monitor" lists of the policy files that were applied.
	monitor []string
	// templates of the engine-level messages
	msgs messages
	// quick leaves the analysis out for command lines no rule can match.
	quick *quickReject
	// grants relax the path rules for covered writes, nil for none.
	grants GrantChecker
	// redirects are the redirect specs of the built-in rules by rule id.
	redirects map[string]RedirectSpec
}

// Evaluate returns the verdict for one call. The Trace holds the rules that
// matched. It never panics: an internal failure becomes ask.
func (e *Engine) Evaluate(c Call, st taint.State) Decision {
	return e.decide(&c, st, false)
}

// Explain returns the same verdict as [Evaluate] with every evaluated rule in
// the Trace, matched or not, for `zaslon explain`.
func (e *Engine) Explain(c Call, st taint.State) Decision {
	return e.decide(&c, st, true)
}

// Notes lists why a policy layer was not applied, for example an unpinned
// project policy. The same lines are part of every Trace.
func (e *Engine) Notes() []string { return append([]string(nil), e.notes...) }

// RuleIDs lists the ids of all rules in evaluation order.
func (e *Engine) RuleIDs() []string {
	ids := make([]string, len(e.rules))
	for i, r := range e.rules {
		ids[i] = r.ID()
	}
	return ids
}

func (e *Engine) decide(c *Call, st taint.State, explain bool) (d Decision) {
	defer func() {
		if recover() != nil {
			d = Decision{Verdict: Ask, RuleID: idInternal, Reason: e.msgs.internalError.render(noValue, 0)}
		}
	}()
	if st.Tainted && e.grants != nil {
		// A person's grant was not given for a session that untrusted content
		// may be steering, so the rules judge as if there were none.
		plain := *e
		plain.grants = nil
		e = &plain
	}
	tr := newTracer(explain, e.cfg.Limits.MaxTraceSteps)
	for _, n := range e.notes {
		tr.add(Step{RuleID: idPolicy, Why: n})
	}
	best := Outcome{}
	lockedAsk := false
	units := e.units(c)
	defer releaseProbes(units)
	for _, u := range units {
		res := e.judge(u, st, tr)
		lockedAsk = lockedAsk || res.LockedAsk
		if rank(res.Verdict) > rank(best.Verdict) {
			best = res
		}
	}
	best.LockedAsk = lockedAsk
	return e.finish(best, tr)
}

func noValue(string) string { return "" }

func (e *Engine) finish(best Outcome, tr *tracer) Decision {
	var redirectRule string
	if _, ok := e.redirects[best.RuleID]; ok && best.Verdict != "" {
		redirectRule = best.RuleID
		if best.Verdict == Allow && !best.Override {
			best = Outcome{}
		}
	}
	d := Decision{
		RedirectRule: redirectRule,
		Verdict:      best.Verdict, RuleID: best.RuleID, Reason: best.Why,
		Locked: best.LockedAsk,
		Intent: best.Intent, Alternative: best.Alternative, Message: best.Message, FixSuggestion: best.FixSuggestion, Refs: best.Refs, Blast: best.Blast, Facts: best.Facts, Trigger: best.Trigger,
	}
	if d.Verdict == "" {
		d.Verdict, d.RuleID = Allow, idDefaultAllow
		d.Reason = e.msgs.defaultAllow.render(noValue, 0)
	}
	d.Trace = tr.finish(e.msgs.traceTruncated.render(noValue, 0))
	return d
}
