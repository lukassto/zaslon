package policy

import (
	"slices"
	"strings"

	"github.com/lukassto/zaslon/internal/taint"
)

// tainted reports whether the session state raises the bar. A state that says
// tainted but carries the lowest tier is inconsistent and counts as the
// highest tier, so a caller that fills only the Tainted flag still fails closed.
func (e *Engine) tainted(st taint.State) bool {
	if !st.Tainted {
		return false
	}
	tier := st.Tier
	if tier == taint.TierTrusted {
		tier = taint.TierUntrusted
	}
	return tier >= e.taintAt
}

// gate escalates the verdict of a unit that uses a gated capability while the
// session is tainted: allow becomes ask, ask becomes deny.
func (e *Engine) gate(o Outcome, st taint.State, tr *tracer) Outcome {
	if !o.matched() || !e.tainted(st) || !e.hasGatedCap(o.Caps) {
		return o
	}
	next := escalate(o.Verdict)
	if next == o.Verdict {
		return o
	}
	o.Verdict = next
	wrap := func(text string) string {
		return e.msgs.taintEscalated.render(func(name string) string {
			if name == "sources" {
				return sourceKinds(st)
			}
			return text
		}, e.cfg.Limits.MaxPlaceholderBytes)
	}
	// The agent sees Message in place of Why, so it must carry the note too.
	if o.Message != "" {
		o.Message = wrap(o.Message)
	}
	o.Why = wrap(o.Why)
	tr.add(Step{RuleID: idTaintGate, Matched: true, Verdict: next, Why: o.Why})
	return o
}

func (e *Engine) hasGatedCap(caps []string) bool {
	for _, c := range caps {
		if _, ok := e.gated[c]; ok {
			return true
		}
	}
	return false
}

func escalate(v Verdict) Verdict {
	switch v {
	case Allow:
		return Ask
	case Ask:
		return Deny
	case Deny:
		return Deny
	default:
		return v
	}
}

// sourceKinds lists the distinct kinds of the taint sources, sorted.
func sourceKinds(st taint.State) string {
	var kinds []string
	for _, s := range st.Sources {
		if !slices.Contains(kinds, s.Kind) {
			kinds = append(kinds, s.Kind)
		}
	}
	slices.Sort(kinds)
	if len(kinds) == 0 {
		return st.Tier.String()
	}
	return strings.Join(kinds, ", ")
}
