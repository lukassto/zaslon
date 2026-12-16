package notify

import (
	"context"
	"errors"
	"slices"
	"time"
)

// Errors of [Sender.Test].
var (
	// ErrUnknownChannel means notify.yml has no channel of that name.
	ErrUnknownChannel = errors.New("notify: no such channel")
	// ErrChannelDisabled means the channel exists but is switched off.
	ErrChannelDisabled = errors.New("notify: the channel is disabled")
)

// Test sends the fixed test message to one channel, whatever the routes say. A
// success lifts a pause that an earlier failure caused. The message holds no
// event data, so it proves the channel and nothing else.
func (s Sender) Test(ctx context.Context, name string) (Result, error) {
	now := s.Now()
	return s.sendNow(ctx, name, s.Texts.TestMessage(now.Format(s.Cfg.TimeLayout), now))
}

// sendNow sends one message to an enabled channel and records the result.
func (s Sender) sendNow(ctx context.Context, name string, m Message) (Result, error) {
	spec, ok := s.Settings.Channels[name]
	switch {
	case !ok:
		return Result{}, ErrUnknownChannel
	case !spec.Enabled:
		return Result{}, ErrChannelDisabled
	}
	st, _ := s.State.Load()
	r := &flushRun{s: s, st: st, now: s.Now(), channels: map[string]Channel{}}
	ch, err := r.channel(name)
	if err != nil {
		r.record(name, Failed(ErrCredential))
		return Failed(ErrCredential), s.State.Save(r.st, r.now)
	}
	ctx, cancel := context.WithTimeout(ctx, s.Settings.Timeout)
	defer cancel()
	res := ch.Send(ctx, m)
	r.record(name, res)
	return res, s.State.Save(r.st, r.now)
}

// ChannelStatus is what `zaslon notify status` shows about one channel.
type ChannelStatus struct {
	Name    string
	Type    string
	Enabled bool
	// Kinds are the event kinds routed to the channel.
	Kinds []Kind
	State ChannelState
}

// Status is the picture of the notifications at one moment.
type Status struct {
	Queued       int
	Dropped      int
	LastFlush    time.Time
	StateDamaged bool
	Channels     []ChannelStatus
}

// Status reads the queue, the state and the settings. It sends nothing and
// reads no secret.
func (s Sender) Status() (Status, error) {
	n, err := s.Outbox.Len()
	if err != nil {
		return Status{}, err
	}
	st, damaged := s.State.Load()
	out := Status{Queued: n, Dropped: st.Dropped, LastFlush: st.LastFlush, StateDamaged: damaged}
	for _, name := range sortedKeys(s.Settings.Channels) {
		spec := s.Settings.Channels[name]
		cs := ChannelStatus{Name: name, Type: spec.Type, Enabled: spec.Enabled, State: st.Channels[name]}
		for _, k := range Kinds() {
			if slices.Contains(s.Settings.Routes[k].To, name) {
				cs.Kinds = append(cs.Kinds, k)
			}
		}
		if spec.digestOn() {
			cs.Kinds = append(cs.Kinds, KindWeeklyDigest)
		}
		out.Channels = append(out.Channels, cs)
	}
	return out, nil
}
