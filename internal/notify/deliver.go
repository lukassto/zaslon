package notify

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"slices"
	"time"
)

// deliver sends an entry to each target that has not taken it, then removes,
// rewrites or drops the file.
func (r *flushRun) deliver(ctx context.Context, e Entry, targets []string) {
	failed, waiting := false, false
	changed := false
	for _, name := range targets {
		if slices.Contains(e.Done, name) {
			continue
		}
		switch r.attempt(ctx, e, name) {
		case outcomeSent:
			e.Done = append(e.Done, name)
			changed = true
			r.st.markSent(e.Event, r.now)
		case outcomeFailed:
			failed = true
		case outcomeWaiting:
			waiting = true
		}
	}
	r.finish(e, targets, changed, failed, waiting)
}

// markSent records a delivery for the dedupe window.
func (st *State) markSent(e Event, now time.Time) {
	if st.Dedupe == nil {
		st.Dedupe = map[string]time.Time{}
	}
	st.Dedupe[dedupeKey(e)] = now
}

// finish settles the file of an entry after a delivery round.
func (r *flushRun) finish(e Entry, targets []string, changed, failed, waiting bool) {
	if failed {
		e.Attempts++
		changed = true
	}
	switch {
	case !failed && !waiting && allDone(e.Done, targets):
		_ = r.s.Outbox.Remove(e.ID)
		return
	case failed && e.Attempts >= r.s.Cfg.Retry.MaxAttempts:
		r.discard(e)
		return
	case changed:
		_ = r.s.Outbox.Update(e)
	}
	if !failed {
		r.rep.Held++
	}
}

func allDone(done, targets []string) bool {
	return !slices.ContainsFunc(targets, func(t string) bool { return !slices.Contains(done, t) })
}

type outcome int

const (
	outcomeSent outcome = iota
	outcomeFailed
	outcomeWaiting
)

// attempt sends to one channel unless something says to wait: the channel is
// paused, the service asked for a pause, or the rate limit is reached.
func (r *flushRun) attempt(ctx context.Context, e Entry, name string) outcome {
	cs := r.st.Channels[name]
	if cs.Dead || r.now.Before(cs.BlockedUntil) || len(cs.Recent(r.now, r.s.Settings.Rate.Per)) >= r.s.Settings.Rate.Max {
		return outcomeWaiting
	}
	ch, err := r.channel(name)
	if err != nil {
		r.record(name, Failed(ErrCredential))
		r.rep.Failed++
		return outcomeFailed
	}
	ctx, cancel := context.WithTimeout(ctx, r.s.Settings.Timeout)
	defer cancel()
	msg, err := r.message(e)
	if err != nil {
		r.rep.Failed++
		return outcomeFailed
	}
	res := ch.Send(ctx, msg)
	r.record(name, res)
	if res.Delivered() {
		r.rep.Sent++
		return outcomeSent
	}
	r.rep.Failed++
	return outcomeFailed
}

// message renders the text of an event. A digest is built when it is sent, from
// what the audit log holds then.
func (r *flushRun) message(e Entry) (Message, error) {
	if e.Kind == KindWeeklyDigest {
		return r.digestMessage(e.Event)
	}
	return r.s.Texts.Render(e.Event, e.At.In(r.now.Location()).Format(r.s.Cfg.TimeLayout)), nil
}

// channel builds a channel once per flush.
func (r *flushRun) channel(name string) (Channel, error) {
	if ch, ok := r.channels[name]; ok {
		return ch, nil
	}
	ch, err := r.s.Channel(name, r.s.Settings.Channels[name])
	if err != nil {
		return nil, err
	}
	r.channels[name] = ch
	return ch, nil
}

// record keeps the result of a send in the state of its channel.
func (r *flushRun) record(name string, res Result) {
	if r.st.Channels == nil {
		r.st.Channels = map[string]ChannelState{}
	}
	cs := r.st.Channels[name]
	cs.LastAt, cs.LastOK, cs.LastError = r.now, res.OK, res.Kind
	switch {
	case res.OK:
		cs.Dead, cs.BlockedUntil = false, time.Time{}
		cs.Sent = append(cs.Sent, r.now)
	case res.Kind == ErrAmbiguous:
		cs.Sent = append(cs.Sent, r.now)
	case res.Kind.Permanent():
		cs.Dead = true
	case res.Kind == ErrRateLimited && res.RetryAfter > 0:
		cs.BlockedUntil = r.now.Add(min(res.RetryAfter, r.s.Settings.Rate.Per))
	}
	r.st.Channels[name] = cs
}

// errLocked means another flush holds the lock.
var errLocked = errors.New("notify: another flush is running")

// lock takes the flush lock. A lock file older than the stale limit belongs to
// a flush that died and is taken over.
func (s Sender) lock() (unlock func(), err error) {
	if err = s.State.FS.MkdirAll(filepath.Dir(s.LockPath), s.Cfg.Files.DirMode); err != nil {
		return nil, fmt.Errorf("notify: create the notify directory: %w", err)
	}
	for range 2 {
		err = s.State.FS.WriteFileExcl(s.LockPath, []byte("1"), s.Cfg.Files.FileMode)
		if err == nil {
			return func() { _ = s.State.FS.Remove(s.LockPath) }, nil
		}
		if !errors.Is(err, fs.ErrExist) {
			return nil, fmt.Errorf("notify: take the flush lock: %w", err)
		}
		info, serr := s.State.FS.Stat(s.LockPath)
		if serr != nil || s.Now().Sub(info.ModTime()) <= s.Cfg.Retry.LockStale {
			return nil, errLocked
		}
		_ = s.State.FS.Remove(s.LockPath)
	}
	return nil, errLocked
}
