package notify

import (
	"context"
	"errors"
	"slices"
	"time"
)

// Sender delivers the events of the outbox. Each Flush is one process of its
// own, so everything it must remember between runs is in the [State] file.
type Sender struct {
	Cfg      Config
	Settings Settings
	Texts    Texts
	Outbox   Outbox
	State    StateStore
	Now      func() time.Time
	// Channel builds the channel of a configured name. The composition decides
	// which transport and which secrets it gets.
	Channel func(name string, spec ChannelSpec) (Channel, error)
	// Digest builds the weekly digest. Without it no digest is queued or sent.
	Digest DigestSource
	// LockPath is the file that keeps two flushes apart.
	LockPath string
}

// Report is what a flush did.
type Report struct {
	// Sent counts deliveries, one per event and channel.
	Sent int
	// Failed counts deliveries that failed and stay queued.
	Failed int
	// Held counts events that wait for the quiet hours, the rate limit, a wait
	// the service asked for or a paused channel.
	Held int
	// Suppressed counts events that repeat one sent a moment ago.
	Suppressed int
	// Dropped counts events that were discarded: too old, too many attempts,
	// invalid or with no route.
	Dropped int
	// Busy is set when another flush was running, and nothing was done.
	Busy bool
	// StateDamaged is set when the state file was unreadable and started afresh.
	StateDamaged bool
}

// flushRun is the working state of one flush.
type flushRun struct {
	s        Sender
	st       State
	now      time.Time
	channels map[string]Channel
	rep      Report
}

// Flush queues the announcements (events that are created at flush time, such
// as a release that ends soon), then sends everything that is due. A failure of
// one event or channel never stops the others.
func (s Sender) Flush(ctx context.Context, announce []Announcement) (Report, error) {
	unlock, err := s.lock()
	if errors.Is(err, errLocked) {
		return Report{Busy: true}, nil
	}
	if err != nil {
		return Report{}, err
	}
	defer unlock()
	st, damaged := s.State.Load()
	run := &flushRun{s: s, st: st, now: s.Now(), channels: map[string]Channel{}, rep: Report{StateDamaged: damaged}}
	run.announce(announce)
	run.announceDigests()
	list, err := s.Outbox.List()
	if err != nil {
		return run.rep, err
	}
	run.drop(list.Invalid)
	for _, e := range list.Entries {
		run.handle(ctx, e)
	}
	run.st.LastFlush = run.now
	return run.rep, s.State.Save(run.st, run.now)
}

func (r *flushRun) drop(n int) {
	r.rep.Dropped += n
	r.st.Dropped += n
}

// announce puts events that are not in the outbox yet into it. An event that
// was announced before is not announced again.
func (r *flushRun) announce(events []Announcement) {
	for _, a := range events {
		e := a.Event
		if _, done := r.st.Announced[e.ID]; done {
			continue
		}
		if r.st.Announced == nil {
			r.st.Announced = map[string]time.Time{}
		}
		if err := r.s.Outbox.Put(Entry{Event: e}); err == nil {
			r.st.Announced[e.ID] = a.Until
		}
	}
}

// handle decides what happens to one entry.
func (r *flushRun) handle(ctx context.Context, e Entry) {
	targets := r.targets(e.Event)
	switch {
	case r.now.Sub(e.At) > r.s.Cfg.Retry.MaxAge || e.Attempts >= r.s.Cfg.Retry.MaxAttempts, len(targets) == 0:
		r.discard(e)
	case r.tooYoung(e):
		r.rep.Held++
	case r.quiet(e.Kind):
		r.rep.Held++
	case r.repeats(e):
		r.rep.Suppressed++
		_ = r.s.Outbox.Remove(e.ID)
	default:
		r.deliver(ctx, e, targets)
	}
}

func (r *flushRun) discard(e Entry) {
	r.drop(1)
	_ = r.s.Outbox.Remove(e.ID)
}

// targets are the enabled channels the route of a kind names. A digest goes to
// its own channel, and only while that channel still has the digest on.
func (r *flushRun) targets(e Event) []string {
	if e.Kind == KindWeeklyDigest {
		if spec, ok := r.s.Settings.Channels[e.Channel]; ok && spec.digestOn() {
			return []string{e.Channel}
		}
		return nil
	}
	var out []string
	for _, name := range r.s.Settings.Routes[e.Kind].To {
		if spec, ok := r.s.Settings.Channels[name]; ok && spec.Enabled && !slices.Contains(out, name) {
			out = append(out, name)
		}
	}
	return out
}

// dedupeKey identifies a repetition.
func dedupeKey(e Event) string { return string(e.Kind) + "|" + e.Rule + "|" + e.Project }

// repeats reports whether an event says what one sent within the window already
// said. An event that a channel took before is never a repeat: its other
// channels still wait for it.
func (r *flushRun) repeats(e Entry) bool {
	if e.Kind == KindReleaseExpiring || e.Kind == KindWeeklyDigest || len(e.Done) > 0 {
		return false
	}
	last, ok := r.st.Dedupe[dedupeKey(e.Event)]
	return ok && r.now.Sub(last) < r.s.Settings.Dedupe.Window
}

// tooYoung reports whether the route of the kind asks for a minimum wait that
// the event has not reached yet. The event stays in the outbox, and the retry
// age limit still ends it.
func (r *flushRun) tooYoung(e Entry) bool {
	return r.now.Sub(e.At) < r.s.Settings.Routes[e.Kind].MinWait
}

// quiet reports whether the kind has to wait for the end of the quiet hours.
func (r *flushRun) quiet(k Kind) bool {
	q := r.s.Settings.Quiet
	if q == nil || slices.Contains(q.Allow, k) {
		return false
	}
	return InQuietHours(r.s.Cfg, *q, r.now)
}

// InQuietHours reports whether now is inside the quiet hours. The span may wrap
// midnight, and equal ends mean the whole day. It compares the wall clock, so a
// change of the clock for summer time moves no event.
func InQuietHours(cfg Config, q Quiet, now time.Time) bool {
	from, err1 := time.Parse(cfg.TimeLayout, q.From)
	to, err2 := time.Parse(cfg.TimeLayout, q.To)
	if err1 != nil || err2 != nil {
		return false
	}
	at := minutes(now.Hour(), now.Minute())
	f, t := minutes(from.Hour(), from.Minute()), minutes(to.Hour(), to.Minute())
	switch {
	case f == t:
		return true
	case f < t:
		return at >= f && at < t
	}
	return at >= f || at < t
}

func minutes(h, m int) int { return h*60 + m } //nolint:mnd // hours to minutes
