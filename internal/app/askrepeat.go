package app

import "strconv"

// AskRepeat tells the owner that the same rule keeps asking in one session.
// Approval fatigue is the risk: a loop of asks gets clicked through. The
// notice only adds words to the reason of an ask. It never changes a verdict,
// approves nothing, and a counter that fails leaves the reason as it was.
// Nil in [Deps] means off.
type AskRepeat struct {
	// After is ask.repeat_notice_after: the notice starts once the rule has
	// asked this many times in the session. 0 means off.
	After int
	// Counter keeps the counts.
	Counter AskCounter
}

// repeatReason returns the reason of an ask with the notice added when the
// rule has asked often enough in this session. Every ask is counted, whether
// or not it gets the notice.
func (e *Evaluator) repeatReason(session, rule, reason string) string {
	r := e.d.AskRepeat
	if r == nil || r.After <= 0 || r.Counter == nil || session == "" || rule == "" {
		return reason
	}
	n, err := r.Counter.Bump(session, rule)
	if err != nil {
		e.report(err)
		return reason
	}
	if n < r.After {
		return reason
	}
	note := e.d.Msg.Text("app.ask_repeat", "n", strconv.Itoa(n))
	if reason == "" {
		return note
	}
	return reason + " " + note
}
