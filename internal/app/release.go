package app

import (
	"slices"
	"time"

	"github.com/lukassto/zaslon/internal/approval"
	"github.com/lukassto/zaslon/internal/audit"
	"github.com/lukassto/zaslon/internal/policy"
	"github.com/lukassto/zaslon/internal/taint"
)

// Footprinter reports where a call works and what it touches. A [Judge] that
// is also a Footprinter ([policy.Engine] is) lets a directory release see the
// paths of a call. Without one, a directory release never lowers anything.
type Footprinter interface {
	Footprint(call policy.Call) policy.Footprint
}

// findRelease looks for an active scoped release that lowers the ask d.
func (e *Evaluator) findRelease(list *approvalList, call policy.Call, d policy.Decision, st taint.State) (approval.Approval, bool) {
	return e.d.Approvals.release(e.d.Judge, list.get(), call, d, st, false)
}

// Release finds the active release of a call among list, the same way the
// hook does and `zaslon explain` shows it. A release never lowers a deny, a
// call of a tainted session, a rule that a release may not cover (guard,
// canary, credential and secret rules), or a subagent call unless the release
// says so. The footprint of the call is asked from judge only when a directory
// release is active, because finding it costs an analysis of the command.
func (a *Approvals) Release(judge any, list []approval.Approval, call policy.Call, d policy.Decision, st taint.State) (approval.Approval, bool) {
	return a.release(judge, list, call, d, st, false)
}

// release is [Approvals.Release], or with suspended set the search for a
// suspended release that would have lowered the ask.
func (a *Approvals) release(judge any, list []approval.Approval, call policy.Call, d policy.Decision, st taint.State, suspended bool) (approval.Approval, bool) {
	if a == nil || a.Now == nil || d.Verdict != policy.Ask || st.Tainted || !a.Config.ReleaseEligible(d.RuleID) {
		return approval.Approval{}, false
	}
	now := a.Now()
	q := approval.ReleaseQuery{Rule: d.RuleID, Subagent: call.Subagent(), Suspended: suspended, Now: now}
	if call.Session != "" {
		q.Session = audit.HashSession(call.Session)
	}
	if !hasActiveRelease(list, now) {
		return approval.Approval{}, false
	}
	// A judge that cannot report a footprint cannot say that the call stays
	// away from the guard, so nothing is lowered.
	foot, ok := footprintOf(judge, call)
	if !ok {
		return approval.Approval{}, false
	}
	q.Foot = foot
	return a.Config.MatchRelease(list, q)
}

// hasActiveRelease says whether any approval of list is a release in force.
func hasActiveRelease(list []approval.Approval, now time.Time) bool {
	return slices.ContainsFunc(list, func(x approval.Approval) bool {
		return x.Kind == approval.KindRelease && x.Active(now) && x.Release != nil
	})
}

func footprintOf(judge any, call policy.Call) (approval.Footprint, bool) {
	fp, ok := judge.(Footprinter)
	if !ok {
		return approval.Footprint{}, false
	}
	f := fp.Footprint(call)
	return approval.Footprint{
		Known: f.Known, Places: f.Places, Commands: f.Commands, ComputedWord: f.ComputedWord,
		Computed: f.Computed, InlineCode: f.InlineCode, Texts: f.Texts, GuardRule: f.GuardRule,
	}, true
}

// reachesGuard says whether a call may reach the guard or its approvals. A
// judge that reports no footprint cannot say, and the answer is no for it:
// the judge of the hook always reports one.
func (a *Approvals) reachesGuard(judge any, call policy.Call) bool {
	f, ok := footprintOf(judge, call)
	return ok && a.Config.TouchesGuard(f)
}
