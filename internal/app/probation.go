package app

import (
	"net/url"
	"strings"
	"time"

	"github.com/lukassto/zaslon/internal/approval"
	"github.com/lukassto/zaslon/internal/audit"
	"github.com/lukassto/zaslon/internal/messages"
	"github.com/lukassto/zaslon/internal/policy"
	"github.com/lukassto/zaslon/internal/slashpath"
	"github.com/lukassto/zaslon/internal/taint"
)

// Prober watches the calls an approval lowers during its probation.
// [approval.Probation] satisfies it.
type Prober interface {
	Watch(a approval.Approval, o approval.Observation, now time.Time) (approval.Outcome, error)
}

// Cwd classes and agent labels of an [approval.Observation].
const (
	cwdProject = "project"
	cwdHome    = "home"
	cwdOutside = "outside"
	agentMain  = "main"
	agentSub   = "sub"
)

// probe lets the probation look at a call that the approval found would lower.
// It returns false when the approval must not lower it: the probation found a
// hard signal in this call or had suspended the approval before. The policy
// has already judged the call without the approval, so d is the base answer
// and nothing is parsed or evaluated a second time. A failure of the log is
// reported and leaves the approval as the person made it: probation never
// widens what an approval allows, and it never blocks a call on its own.
func (e *Evaluator) probe(found approval.Approval, call policy.Call, d policy.Decision, st taint.State, shape string, res *approvalResult) bool {
	a := e.d.Approvals
	if a.Probation == nil {
		return true
	}
	now := a.Now()
	out, err := a.Probation.Watch(found, e.observe(call, d, st, shape), now)
	e.report(err)
	if out.Lower {
		return true
	}
	res.Suspension = &suspension{ID: found.ID, At: now.UTC().Format(time.RFC3339), Signal: out.Signal}
	return false
}

// suspension is a probation suspension that explains why a call asks again.
type suspension struct{ ID, At, Signal string }

func (e *Evaluator) observe(call policy.Call, d policy.Decision, st taint.State, shape string) approval.Observation {
	a := e.d.Approvals
	o := approval.Observation{
		Verdict: string(d.Verdict), Rule: d.RuleID, Shape: shape, Project: call.ProjectDir,
		Host: hostOf(call.URL), Cwd: cwdClass(call), Agent: agentMain, AgentType: call.AgentType,
		Blast: d.Blast, Tainted: st.Tainted || len(st.Sources) > 0,
	}
	if call.Subagent() {
		o.Agent = agentSub
	}
	if call.Session != "" {
		o.Session = audit.HashSession(call.Session)
	}
	if a.Remote != nil {
		o.Remote = a.Remote(call.ProjectDir)
	}
	return o
}

func hostOf(raw string) string {
	if raw == "" {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	return strings.ToLower(u.Hostname())
}

func cwdClass(call policy.Call) string {
	switch {
	case call.Cwd == "" || call.ProjectDir == "" || slashpath.Inside(call.Cwd, call.ProjectDir):
		return cwdProject
	case call.Home != "" && call.Cwd == call.Home:
		return cwdHome
	}
	return cwdOutside
}

// suspendedNote says why a call asks again when a suspended approval would
// have covered it. It returns "" when none would. The search runs only when
// the approvals file holds a suspended approval, so the common call pays
// nothing.
func (e *Evaluator) suspendedNote(list *approvalList, call policy.Call, d policy.Decision, st taint.State, shape string) string {
	a := e.d.Approvals
	all := list.get()
	if st.Tainted || d.Verdict != policy.Ask || !hasSuspended(all) {
		return ""
	}
	var found approval.Approval
	var ok bool
	if shape != "" && a.Config.Eligible(d.RuleID) && !a.reachesGuard(e.d.Judge, call) {
		found, ok = e.findApproval(list, call, d.RuleID, shape, true)
	}
	if !ok {
		found, ok = a.release(e.d.Judge, all, call, d, st, true)
	}
	if !ok || found.Suspended == nil {
		return ""
	}
	return e.d.Msg.Text("app.probation.suspended", "id", found.ID, "at", found.Suspended.At, "reason", e.signalText(found.Suspended.Signal))
}

func hasSuspended(list []approval.Approval) bool {
	for _, x := range list {
		if x.Suspended != nil {
			return true
		}
	}
	return false
}

func (e *Evaluator) signalText(signal string) string { return SignalText(e.d.Msg, signal) }

// signalKeys maps each drift signal to its message.
func signalKeys() map[string]string {
	return map[string]string{
		approval.SignalOutsideProject:   "app.probation.signal.outside_project",
		approval.SignalNewRemote:        "app.probation.signal.new_remote",
		approval.SignalEarlierUntrusted: "app.probation.signal.earlier_untrusted",
		approval.SignalOtherAgent:       "app.probation.signal.other_agent",
		approval.SignalNewHost:          "app.probation.signal.new_host",
		approval.SignalLargerBlast:      "app.probation.signal.larger_blast",
		approval.SignalTightShape:       "app.probation.signal.tight_shape",
	}
}

// SignalText is the sentence that names a drift signal.
func SignalText(msg messages.Messages, signal string) string {
	if key, ok := signalKeys()[signal]; ok {
		return msg.Text(key)
	}
	return signal
}
