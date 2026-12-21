package app

import (
	"github.com/lukassto/zaslon/internal/audit"
	"github.com/lukassto/zaslon/internal/taint"
)

const (
	// eventTaintDecay is the audit event of a taint that dropped after a quiet period.
	eventTaintDecay = "taint_decay"
	// reasonQuietPeriod is the reason code of that event.
	reasonQuietPeriod = "quiet-period"
)

// recordDecay writes the audit entry of a taint that dropped. The store sets
// [taint.State.Decayed] on the one read that dropped it, so there is one entry
// per decay. The preview names the tier the session had, never a source.
func (e *Evaluator) recordDecay(session string, st taint.State) {
	if st.Decayed == nil {
		return
	}
	e.record(audit.Entry{
		Event: eventTaintDecay, Session: session, Reason: reasonQuietPeriod,
		Preview: "tier:" + st.Decayed.Tier.String(),
	})
}
