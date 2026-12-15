package app

import (
	"slices"
	"strings"
	"time"

	"github.com/lukassto/zaslon/internal/approval"
	"github.com/lukassto/zaslon/internal/policy"
	"github.com/lukassto/zaslon/internal/taint"
)

// ApprovalSource lists the approvals. [approval.Store] satisfies it.
type ApprovalSource interface {
	List() ([]approval.Approval, error)
}

// Approvals is what the evaluator needs to lower an ask to an allow.
type Approvals struct {
	Config approval.Config
	Source ApprovalSource
	Shaper *approval.Shaper
	// Remote returns the normalised git remote of a project directory. Nil
	// means remote-scoped approvals never match.
	Remote func(dir string) string
	// Basis names the rules in force, see [approval.Query.Basis]. It is called
	// only when a learned approval exists, because finding it costs a read.
	// Nil means no learned approval matches.
	Basis func() string
	// Probation watches every call an approval lowers and suspends the
	// approval on drift. Nil means no probation.
	Probation Prober
	Now       func() time.Time
}

// approvalResult is what [Evaluator.applyApproval] found out about a decision.
type approvalResult struct {
	// Shape is the shape of the call, set when the verdict was an ask.
	Shape string
	// ID is the id of the approval that lowered the verdict, or "".
	ID string
	// Release is the scope ("dir" or "session") of the release that lowered the
	// verdict, or "" when a typed approval or nothing did.
	Release string
	// Suspension is set when the probation kept an approval from lowering the call.
	Suspension *suspension
}

// approvalList reads the approvals file at most once per call.
type approvalList struct {
	e    *Evaluator
	list []approval.Approval
	done bool
}

// get returns the approvals. A source that cannot be read is reported once and
// counts as "no approval".
func (l *approvalList) get() []approval.Approval {
	if l.done {
		return l.list
	}
	l.done = true
	a := l.e.d.Approvals
	if a.Source == nil || a.Now == nil {
		return nil
	}
	list, err := a.Source.List()
	if err != nil {
		l.e.report(err)
		return nil
	}
	l.list = list
	return list
}

// applyApproval lowers an ask to an allow when an active approval covers the
// call: first a typed approval for its rule, shape and project, then a scoped
// release of its directory or session. It never changes a deny or an allow,
// never acts on a guard rule and never acts when the session is tainted:
// untrusted content may have steered the agent to this call, and a person's
// earlier "yes" was not given for that. A typed approval never acts for a
// subagent: it is given to the session the person talks to, and a subagent
// works on its own instructions. A release does only when it says so. Any
// failure leaves the ask in place.
func (e *Evaluator) applyApproval(call policy.Call, d policy.Decision, st taint.State) (policy.Decision, approvalResult) {
	a := e.d.Approvals
	var res approvalResult
	if a == nil || d.Verdict != policy.Ask {
		return d, res
	}
	list := &approvalList{e: e}
	if !call.Subagent() && a.Shaper != nil {
		if shape, ok := a.Shaper.Shape(approval.Call{Tool: call.Tool, Command: call.Command, URL: call.URL, HasPath: len(call.Paths) > 0}); ok {
			res.Shape = shape
			if found, ok := e.typedApproval(list, call, d.RuleID, shape, st); ok && e.probe(found, call, d, st, shape, &res) {
				d.Verdict = policy.Allow
				res.ID = found.ID
				return d, res
			}
		}
	}
	if found, ok := e.findRelease(list, call, d, st); ok && e.probe(found, call, d, st, res.Shape, &res) {
		d.Verdict = policy.Allow
		res.ID, res.Release = found.ID, found.Release.Scope()
		return d, res
	}
	d.Reason = e.explainSuspension(list, call, d, st, res)
	return d, res
}

// explainSuspension adds the reason a suspended approval gives to the reason
// of an ask that stays an ask.
func (e *Evaluator) explainSuspension(list *approvalList, call policy.Call, d policy.Decision, st taint.State, res approvalResult) string {
	var note string
	if s := res.Suspension; s != nil {
		note = e.d.Msg.Text("app.probation.suspended", "id", s.ID, "at", s.At, "reason", e.signalText(s.Signal))
	} else {
		note = e.suspendedNote(list, call, d, st, res.Shape)
	}
	if note == "" {
		return d.Reason
	}
	return strings.TrimSpace(d.Reason + "\n" + note)
}

// typedApproval finds the typed approval that may lower the ask: not in a
// tainted session, only for a rule that allows approvals, and never for a call
// that may reach the guard.
func (e *Evaluator) typedApproval(list *approvalList, call policy.Call, rule, shape string, st taint.State) (approval.Approval, bool) {
	a := e.d.Approvals
	if st.Tainted || !a.Config.Eligible(rule) {
		return approval.Approval{}, false
	}
	found, ok := e.findApproval(list, call, rule, shape, false)
	if !ok || a.reachesGuard(e.d.Judge, call) {
		return approval.Approval{}, false
	}
	return found, true
}

// findApproval looks for an active typed approval of the call, or with
// suspended set for a suspended one.
func (e *Evaluator) findApproval(list *approvalList, call policy.Call, rule, shape string, suspended bool) (approval.Approval, bool) {
	a := e.d.Approvals
	all := list.get()
	q := approval.Query{Rule: rule, Shape: shape, Project: call.ProjectDir, Suspended: suspended, Now: a.Now()}
	if a.Basis != nil && slices.ContainsFunc(all, func(x approval.Approval) bool { return x.Kind == approval.KindLearned }) {
		q.Basis = a.Basis()
	}
	if a.Remote != nil {
		q.Remote = func() string { return a.Remote(call.ProjectDir) }
	}
	return a.Config.Match(all, q)
}
