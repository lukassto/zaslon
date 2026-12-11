package app

import (
	"slices"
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
	Now   func() time.Time
}

// approvalResult is what [Evaluator.applyApproval] found out about a decision.
type approvalResult struct {
	// Shape is the shape of the call, set when the verdict was an ask.
	Shape string
	// ID is the id of the approval that lowered the verdict, or "".
	ID string
}

// applyApproval lowers an ask to an allow when an active approval covers the
// rule, the shape and the project. It never changes a deny or an allow, never
// acts on a guard rule and never acts when the session is tainted: untrusted
// content may have steered the agent to this call, and a person's earlier "yes"
// was not given for that. It never acts for a subagent either: an approval is
// given to the session the person talks to, and a subagent works on its own
// instructions. Any failure leaves the ask in place.
func (e *Evaluator) applyApproval(call policy.Call, d policy.Decision, st taint.State) (policy.Decision, approvalResult) {
	a := e.d.Approvals
	var res approvalResult
	if a == nil || d.Verdict != policy.Ask || a.Shaper == nil || call.Subagent() {
		return d, res
	}
	shape, ok := a.Shaper.Shape(approval.Call{Tool: call.Tool, Command: call.Command, URL: call.URL, HasPath: len(call.Paths) > 0})
	if !ok {
		return d, res
	}
	res.Shape = shape
	if st.Tainted || !a.Config.Eligible(d.RuleID) {
		return d, res
	}
	found, ok := e.findApproval(call, d.RuleID, shape)
	if !ok {
		return d, res
	}
	d.Verdict = policy.Allow
	res.ID = found.ID
	return d, res
}

// findApproval looks for an active approval of the call. A source that cannot
// be read is reported and counts as "no approval".
func (e *Evaluator) findApproval(call policy.Call, rule, shape string) (approval.Approval, bool) {
	a := e.d.Approvals
	if a.Source == nil || a.Now == nil {
		return approval.Approval{}, false
	}
	list, err := a.Source.List()
	if err != nil {
		e.report(err)
		return approval.Approval{}, false
	}
	q := approval.Query{Rule: rule, Shape: shape, Project: call.ProjectDir, Now: a.Now()}
	if a.Basis != nil && slices.ContainsFunc(list, func(x approval.Approval) bool { return x.Kind == approval.KindLearned }) {
		q.Basis = a.Basis()
	}
	if a.Remote != nil {
		q.Remote = func() string { return a.Remote(call.ProjectDir) }
	}
	return a.Config.Match(list, q)
}
