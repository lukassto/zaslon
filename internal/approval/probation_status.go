package approval

import (
	"errors"
	"fmt"
	"io/fs"
	"time"
)

// Probation states.
const (
	StateWatching  = "watching"
	StateConfirmed = "confirmed"
	StateSuspended = "suspended"
)

// Status is the state of one approval's probation, for lists and the UI.
type Status struct {
	State string
	// Calls is the number of lowered calls watched, Soft how many raised a
	// soft signal and Hard how many a hard one.
	Calls, Soft, Hard int
	// Of is the number of calls the probation lasts at most.
	Of int
	// Until is when the probation ends at the latest.
	Until time.Time
	// Signal is the hard signal that suspended the approval, "" otherwise.
	Signal string
	// Base counts the base verdicts of the watched calls, for example ask.
	Base map[string]int
}

// Statuses returns the status of every approval of list that has one. The
// state is derived from the log and the approval, so it needs no extra
// bookkeeping: a probation is confirmed when its days or calls are used up
// and nothing suspended the approval.
func (p *Probation) Statuses(list []Approval, now time.Time) (map[string]Status, error) {
	all, err := p.readAll()
	out := make(map[string]Status, len(list))
	for _, a := range list {
		h := all[a.ID]
		pc := p.cfg.Probation
		st := Status{State: StateWatching, Calls: len(h.calls), Of: pc.Calls, Until: pc.end(a), Base: map[string]int{}}
		for _, r := range h.calls {
			st.Base[r.Verdict]++
			if len(r.Signals) > 0 {
				if pc.firstHard(r.Signals) != "" {
					st.Hard++
				} else {
					st.Soft++
				}
			}
		}
		switch sig, ok := h.suspension(); {
		case a.Suspended != nil:
			st.State, st.Signal = StateSuspended, a.Suspended.Signal
		case ok:
			st.State, st.Signal = StateSuspended, sig
		case pc.over(a, h.calls, now):
			st.State = StateConfirmed
		}
		out[a.ID] = st
	}
	return out, err
}

// Compact removes the records of approvals that are no longer in keep, so the
// log does not outgrow the approvals it watches. A line it does not understand
// stays: it may be a record of a newer binary.
func (p *Probation) Compact(keep []Approval) error {
	data, err := p.fs.ReadFile(p.path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("approval: read probation log: %w", err)
	}
	ids := map[string]bool{}
	for _, a := range keep {
		ids[a.ID] = true
	}
	var out []byte
	eachRecord(data, func(line []byte, r Record, ok bool) {
		if !ok || ids[r.Approval] {
			out = append(append(out, line...), '\n')
		}
	})
	if len(out) == len(data) {
		return nil
	}
	return p.fs.WriteFile(p.path, out, fileMode)
}
