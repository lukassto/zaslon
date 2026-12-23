package policy

import (
	"github.com/lukassto/zaslon/internal/taint"
)

// judge runs all rules on one unit and reduces their outcomes: the strictest
// verdict wins, the first rule wins a tie, an explicit user allow may lower
// an ask when no locked rule objects, and taint gating then escalates.
func (e *Engine) judge(u *unit, st taint.State, tr *tracer) Outcome {
	var matched []Outcome
	for _, r := range e.rules {
		o := r.Evaluate(u)
		o.RuleID = r.ID()
		tr.add(Step{RuleID: o.RuleID, Matched: o.matched(), Verdict: o.Verdict, Why: o.Why})
		if o.matched() {
			matched = append(matched, o)
		}
	}
	res := e.gate(reduce(matched), st, tr)
	if res.matched() {
		res.Trigger = triggerOf(u, res.Cmd)
	}
	return res
}

// reduce picks the winning outcome of one unit and collects all capabilities.
func reduce(matched []Outcome) Outcome {
	var best, override Outcome
	var caps []string
	lockedAsk := false
	for _, o := range matched {
		caps = append(caps, o.Caps...)
		switch {
		case o.Override:
			if !override.matched() {
				override = o
			}
		case rank(o.Verdict) > rank(best.Verdict):
			best = o
		}
		if o.Locked && rank(o.Verdict) >= rank(Ask) {
			lockedAsk = true
		}
	}
	if override.matched() && best.Verdict == Ask && !lockedAsk {
		best = override
	}
	best.Caps = caps
	best.LockedAsk = lockedAsk
	return best
}
