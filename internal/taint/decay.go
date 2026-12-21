package taint

import (
	"slices"
	"time"
)

// Why a taint does not decay, as shown by [Store.DecayPlan]. A source kind
// from the never-decay list is reported by its own name.
const (
	// NeverDisabled means taint.decay is 0.
	NeverDisabled = "disabled"
	// NeverUnknownAge means the state has no time of its last mark.
	NeverUnknownAge = "unknown-age"
)

// DecayPlan says when the taint of a state drops.
type DecayPlan struct {
	// Never is why the taint does not decay, or "" when it does.
	Never string
	// In is the time left of the quiet period when Never is empty. It is zero or
	// negative once the period is over.
	In time.Duration
}

// DecayPlan returns when st decays. A state without taint has no plan.
func (s *Store) DecayPlan(st State) (DecayPlan, bool) {
	if !st.Tainted {
		return DecayPlan{}, false
	}
	switch kind := s.neverKind(st); {
	case s.cfg.Decay.After <= 0:
		return DecayPlan{Never: NeverDisabled}, true
	case kind != "":
		return DecayPlan{Never: kind}, true
	case st.Last.IsZero():
		return DecayPlan{Never: NeverUnknownAge}, true
	}
	return DecayPlan{In: s.cfg.Decay.After - s.deps.Clock.Now().Sub(st.Last)}, true
}

// neverKind is the source kind that keeps st from decaying, or "". The pinned
// kind survives eviction from the source list, the list covers a kind that was
// added to the data after the state was written.
func (s *Store) neverKind(st State) string {
	if st.Pinned != "" {
		return st.Pinned
	}
	for _, src := range st.Sources {
		if slices.Contains(s.cfg.Decay.NeverKinds, src.Kind) {
			return src.Kind
		}
	}
	return ""
}

// decayDue is true when st is tainted, may decay and was quiet for the decay
// period. A clock that went backwards never makes a taint decay.
func (s *Store) decayDue(st State, now time.Time) bool {
	after := s.cfg.Decay.After
	if after <= 0 || !st.Tainted || st.Last.IsZero() || s.neverKind(st) != "" {
		return false
	}
	return now.Sub(st.Last) >= after
}

// decay drops the taint of a session under the lock and returns the clean
// state with [State.Decayed] set. It checks again under the lock, because a
// mark may have refreshed the state meanwhile. Any failure leaves the taint
// in place and returns the tainted state with the error.
func (s *Store) decay(path string) (State, error) {
	unlock, err := s.lock()
	if err != nil {
		return s.stored(path, err)
	}
	defer unlock()
	cur, err := s.read(path)
	if err != nil {
		return failedState(), err
	}
	now := s.deps.Clock.Now()
	if !s.decayDue(cur, now) {
		return cur, nil
	}
	clean := State{Last: cur.Last, DecayedAt: now.UTC(), Project: cur.Project, Blocked: cur.Blocked}
	if err := s.write(path, clean); err != nil {
		return cur, err
	}
	clean.Decayed = &Decay{Tier: cur.Tier, Sources: len(cur.Sources)}
	return clean, nil
}

// stored is the state on disk together with err, for a decay that could not run.
func (s *Store) stored(path string, err error) (State, error) {
	st, rerr := s.read(path)
	if rerr != nil {
		return failedState(), err
	}
	return st, err
}
