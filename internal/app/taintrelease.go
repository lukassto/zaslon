package app

import (
	"time"

	"github.com/lukassto/zaslon/internal/audit"
	"github.com/lukassto/zaslon/internal/hook"
	"github.com/lukassto/zaslon/internal/policy"
	"github.com/lukassto/zaslon/internal/taint"
	"github.com/lukassto/zaslon/internal/taint/held"
)

const (
	// ruleTaintReleased is the rule id of the allow that uses up the owner's
	// release of one call.
	ruleTaintReleased = "zaslon.taint-released"
	// reasonTaintReleased is the audit reason code of that call.
	reasonTaintReleased = "taint-released"
	// ShortReleaseID is how many characters of a release id the deny message
	// names. The owner may type more.
	ShortReleaseID = 8
)

// TaintRelease switches the one-call release on. Nil in [Deps] means off: a
// denied call is then not recorded and the owner can only clear the session.
type TaintRelease struct {
	// HeldWindow is how long a held call can be released, taint.held_call_window.
	HeldWindow time.Duration
	// Now is the clock. Tests pass a fake.
	Now func() time.Time
}

// releaseFiles returns the session file store when the release is on and the
// store can hold the record.
func (e *Evaluator) releaseFiles() (SessionFiles, bool) {
	r := e.d.TaintRelease
	if r == nil || r.HeldWindow <= 0 || r.Now == nil {
		return nil, false
	}
	files, ok := e.d.Taint.(SessionFiles)
	return files, ok
}

// releaseState is what the release logic found out about one call.
type releaseState struct {
	// id is the id the owner types, "" when the call cannot be released.
	id string
	// used says that the owner's release was used up by this call.
	used bool
}

// taintRelease handles a call that taint held back. The call is judged again
// as a session without taint would be judged, with the same checks that only
// tighten, and a call that this judgement denies is not releasable at all.
// Otherwise a release of the owner that is in force for the same input is used
// up and the verdict becomes the clean one, and without a release the call is
// recorded, so the owner can release it. Calls that taint did not hold are
// left alone, so a release never lowers a rule of the guard. A failure of the
// record is reported and leaves the verdict as it is.
func (e *Evaluator) taintRelease(in, orig hook.Input, call policy.Call, d policy.Decision) (policy.Decision, releaseState) {
	files, ok := e.releaseFiles()
	if !ok || in.SessionID == "" || !heldByTaint(d) || e.d.Monitor.Observes(d) {
		return d, releaseState{}
	}
	clean := e.cleanDecision(in, call)
	if clean.Verdict != policy.Allow && clean.Verdict != policy.Ask {
		return d, releaseState{}
	}
	hash := inputHash(orig)
	st := releaseState{id: held.ID(taint.SessionID(in.SessionID), hash)}
	used, err := e.holdOrUse(files, in.SessionID, held.Entry{Hash: hash, Tool: orig.ToolName, Rule: d.RuleID})
	e.report(err)
	if err != nil {
		return d, releaseState{}
	}
	if !used {
		return d, st
	}
	st.used = true
	if clean.Verdict == policy.Ask {
		return clean, st
	}
	return policy.Decision{
		Verdict: policy.Allow, RuleID: ruleTaintReleased,
		Reason: e.d.Msg.Text("app.taint_release.reason", "tool", orig.ToolName, "rule", d.RuleID),
	}, st
}

// holdOrUse uses up the release of the entry's input when the owner gave one
// that is in force, and otherwise records the entry as held. It reports
// whether a release was used.
func (e *Evaluator) holdOrUse(files SessionFiles, session string, entry held.Entry) (bool, error) {
	now := e.d.TaintRelease.Now()
	var used bool
	err := files.UpdateSidecar(session, held.Suffix, func(old []byte) ([]byte, error) {
		rec, err := held.Parse(old)
		if err != nil {
			return nil, err
		}
		if next, ok := rec.Consume(now, entry.Hash); ok {
			used = true
			return next.Encode()
		}
		return rec.Hold(now, e.d.TaintRelease.HeldWindow, entry).Encode()
	})
	return used, err
}

// cleanDecision is the verdict the call would get in a session without taint:
// the policy engine, the MCP checks and the denied path follow-up. Approvals
// and the value provenance are left out, so an ask stays an ask.
func (e *Evaluator) cleanDecision(in hook.Input, call policy.Call) policy.Decision {
	var none taint.State
	d := e.judge(in, call, none)
	d = e.mcpGuard(in, call, none, d)
	return e.deniedPathGuard(in.ToolName, in.SessionID, call, d)
}

// releaseLift is the id to name in the hint for the owner, or "" when the call
// cannot be released.
func releaseLift(st releaseState) string {
	if st.id == "" || st.used {
		return ""
	}
	return st.id[:ShortReleaseID]
}

// annotateRelease marks the audit entry of a call that used up a release, so
// the log shows the single use and the release it belongs to.
func annotateRelease(entry *audit.Entry, st releaseState) {
	if !st.used {
		return
	}
	entry.Reason = reasonTaintReleased
	entry.Preview = "release " + st.id[:ShortReleaseID]
}
