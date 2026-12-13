package cli

import (
	"github.com/lukassto/zaslon/internal/app"
	"github.com/lukassto/zaslon/internal/approval"
)

// openProbation returns the probation log of the state directory, or nil when
// the file system cannot append or the state directory is not usable.
func (c allowCmd) openProbation(su allowSetup) *approval.Probation {
	return c.probation(su.cfg, su.ac, su.store)
}

// probationStatus reads the probation state of every approval. A log that
// cannot be read leaves the list without probation lines, never without rows.
func (c allowCmd) probationStatus(su allowSetup, list []approval.Approval) map[string]approval.Status {
	p := c.openProbation(su)
	if p == nil {
		return nil
	}
	status, err := p.Statuses(list, c.Now())
	if err != nil {
		c.printf(c.Err, "cli.error", "error", err.Error())
	}
	return status
}

// probationRow prints the line under a row of `allow list`. An approval whose
// probation is unknown has none.
func (c allowCmd) probationRow(st approval.Status) {
	switch st.State {
	case approval.StateWatching:
		c.printf(c.Out, "cli.allow.probation_watching", "calls", itoa(st.Calls), "of", itoa(st.Of), "until", st.Until.UTC().Format("2006-01-02 15:04"), "soft", itoa(st.Soft))
	case approval.StateConfirmed:
		c.printf(c.Out, "cli.allow.probation_confirmed", "calls", itoa(st.Calls), "soft", itoa(st.Soft))
	case approval.StateSuspended:
		c.printf(c.Out, "cli.allow.probation_suspended", "reason", app.SignalText(c.Msg, st.Signal), "calls", itoa(st.Calls))
	}
}

// compactProbation drops the probation records of approvals that no longer exist.
func (c allowCmd) compactProbation(su allowSetup) {
	p := c.openProbation(su)
	list, err := su.store.List()
	if p == nil || err != nil {
		return
	}
	if err := p.Compact(list); err != nil {
		c.printf(c.Err, "cli.error", "error", err.Error())
	}
}
