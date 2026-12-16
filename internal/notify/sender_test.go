package notify

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

// provision puts the credentials of the twoChannels fixture in place.
func (w *world) provision() {
	_ = w.fs.WriteFile("/home/p/ntfy.token", []byte("ntfy-secret\n"), 0o600)
	_ = w.fs.WriteFile("/home/p/hook.url", []byte("https://hook.example.test/in\n"), 0o600)
	w.run.out = "https://hooks.slack.test/T/B/X\n"
}

func (w *world) hosts() []string {
	out := make([]string, 0, len(w.tr.requests))
	for _, r := range w.tr.requests {
		out = append(out, strings.SplitN(strings.TrimPrefix(r.URL, "https://"), "/", 2)[0])
	}
	return out
}

func TestFlushDeliversOnceAndEmptiesTheOutbox(t *testing.T) {
	w := newWorld(t, twoChannels)
	w.provision()
	w.queue(KindAskWaiting, "bash.rm", "app")
	rep := w.flush()
	if rep.Sent != 1 || w.queued() != 0 || len(w.tr.requests) != 1 {
		t.Fatalf("report %+v, queued %d, requests %d", rep, w.queued(), len(w.tr.requests))
	}
	if got := w.flush(); got.Sent != 0 || len(w.tr.requests) != 1 {
		t.Errorf("a second flush sent again: %+v", got)
	}
}

func TestFlushReadsNoSecretWhenThereIsNothingToSend(t *testing.T) {
	w := newWorld(t, twoChannels)
	w.flush()
	if len(w.run.calls) != 0 || len(w.built) != 0 {
		t.Errorf("keychain calls %v, channels built %v", w.run.calls, w.built)
	}
}

func TestFlushFansOutAndRetriesOnlyTheFailedChannel(t *testing.T) {
	w := newWorld(t, twoChannels)
	w.provision()
	fail := true
	w.tr.answer = func(r Request) (Response, error) {
		if strings.Contains(r.URL, "hooks.slack.test") && fail {
			return Response{Status: 503}, nil
		}
		return Response{Status: 200}, nil
	}
	w.queue(KindSecretRedacted, "", "app")
	rep := w.flush()
	if rep.Sent != 1 || rep.Failed != 1 || w.queued() != 1 {
		t.Fatalf("first flush %+v, queued %d", rep, w.queued())
	}
	fail = false
	rep = w.flush()
	if rep.Sent != 1 || w.queued() != 0 {
		t.Fatalf("second flush %+v, queued %d", rep, w.queued())
	}
	if got := w.hosts(); len(got) != 3 || got[2] != "hooks.slack.test" {
		t.Errorf("requests went to %v: ntfy must not get the event twice", got)
	}
}

func TestFlushDropsAnEventAfterTooManyFailures(t *testing.T) {
	w := newWorld(t, oneChannel)
	w.provision()
	w.tr.answer = func(Request) (Response, error) { return Response{Status: 500}, nil }
	w.queue(KindAskWaiting, "r", "p")
	for i := range w.cfg.Retry.MaxAttempts {
		w.clk.Advance(time.Minute)
		if w.queued() != 1 {
			t.Fatalf("flush %d: event already gone", i)
		}
		w.flush()
	}
	if w.queued() != 0 {
		t.Error("the event stayed after the last attempt")
	}
}

func TestFlushDropsAnOldEvent(t *testing.T) {
	w := newWorld(t, oneChannel)
	w.provision()
	w.queue(KindAskWaiting, "r", "p")
	w.clk.Advance(w.cfg.Retry.MaxAge + time.Minute)
	rep := w.flush()
	if rep.Dropped != 1 || rep.Sent != 0 || w.queued() != 0 || len(w.tr.requests) != 0 {
		t.Errorf("report %+v", rep)
	}
}

func TestFlushDropsUnroutedAndDisabled(t *testing.T) {
	doc := strings.Replace(oneChannel, "enabled: true", "enabled: false", 1)
	w := newWorld(t, doc)
	w.provision()
	w.queue(KindAskWaiting, "r", "p")
	w.queue(KindReleaseExpiring, "", "p")
	rep := w.flush()
	if rep.Dropped != 2 || len(w.tr.requests) != 0 || w.queued() != 0 {
		t.Errorf("report %+v", rep)
	}
}

func TestFlushDedupe(t *testing.T) {
	w := newWorld(t, oneChannel)
	w.provision()
	w.queue(KindAskWaiting, "bash.rm", "app")
	w.clk.Advance(time.Second)
	w.queue(KindAskWaiting, "bash.rm", "app")
	w.clk.Advance(time.Second)
	w.queue(KindAskWaiting, "bash.rm", "other")
	rep := w.flush()
	if rep.Sent != 2 || rep.Suppressed != 1 {
		t.Errorf("same event twice in one flush: %+v", rep)
	}
	w.clk.Advance(time.Minute)
	w.queue(KindAskWaiting, "bash.rm", "app")
	if rep = w.flush(); rep.Suppressed != 1 || rep.Sent != 0 {
		t.Errorf("inside the window: %+v", rep)
	}
	w.clk.Advance(w.set.Dedupe.Window + time.Second)
	w.queue(KindAskWaiting, "bash.rm", "app")
	if rep = w.flush(); rep.Sent != 1 {
		t.Errorf("after the window: %+v", rep)
	}
}

func TestFlushRateLimitHoldsThenReleases(t *testing.T) {
	doc := oneChannel + "rate_limit: {max: 2, per: 1h}\ndedupe: {window: 1ns}\n"
	w := newWorld(t, doc)
	w.provision()
	for i := range 4 {
		w.clk.Advance(time.Second)
		w.queue(KindAskWaiting, "r"+string(rune('a'+i)), "p")
	}
	w.clk.Advance(time.Second)
	rep := w.flush()
	if rep.Sent != 2 || rep.Held != 2 || w.queued() != 2 {
		t.Fatalf("first flush %+v queued %d", rep, w.queued())
	}
	if rep = w.flush(); rep.Sent != 0 || rep.Held != 2 {
		t.Fatalf("still inside the hour: %+v", rep)
	}
	w.clk.Advance(time.Hour)
	if rep = w.flush(); rep.Sent != 2 || w.queued() != 0 {
		t.Fatalf("after the hour: %+v queued %d", rep, w.queued())
	}
}

func TestFlushHonoursRetryAfter(t *testing.T) {
	w := newWorld(t, oneChannel)
	w.provision()
	limited := true
	w.tr.answer = func(Request) (Response, error) {
		if limited {
			return Response{Status: 429, RetryAfter: 30 * time.Second}, nil
		}
		return Response{Status: 200}, nil
	}
	w.queue(KindAskWaiting, "r", "p")
	w.flush()
	limited = false
	w.clk.Advance(10 * time.Second)
	if rep := w.flush(); rep.Sent != 0 || len(w.tr.requests) != 1 {
		t.Errorf("sent before the wait ended: %+v", rep)
	}
	w.clk.Advance(30 * time.Second)
	if rep := w.flush(); rep.Sent != 1 {
		t.Errorf("after the wait: %+v", rep)
	}
}

func TestFlushPausesAChannelAfterAPermanentFailureUntilATestSucceeds(t *testing.T) {
	w := newWorld(t, oneChannel)
	w.provision()
	status := 403
	w.tr.answer = func(Request) (Response, error) { return Response{Status: status}, nil }
	w.queue(KindAskWaiting, "r", "p")
	w.flush()
	st, _ := w.sender().Status()
	if !st.Channels[0].State.Dead || st.Queued != 1 {
		t.Fatalf("status %+v", st)
	}
	status = 200
	w.clk.Advance(time.Minute)
	if rep := w.flush(); rep.Sent != 0 || len(w.tr.requests) != 1 {
		t.Errorf("a paused channel was used: %+v", rep)
	}
	res, err := w.sender().Test(context.Background(), "hook")
	if err != nil || !res.OK {
		t.Fatalf("test: %+v %v", res, err)
	}
	if rep := w.flush(); rep.Sent != 1 {
		t.Errorf("after a good test: %+v", rep)
	}
}

func TestFlushDoesNotRepeatAfterAnAmbiguousFailure(t *testing.T) {
	w := newWorld(t, oneChannel)
	w.provision()
	w.tr.answer = func(Request) (Response, error) { return Response{}, errors.New("timeout after the write") }
	w.queue(KindAskWaiting, "r", "p")
	rep := w.flush()
	if rep.Sent != 1 || w.queued() != 0 || len(w.tr.requests) != 1 {
		t.Errorf("report %+v: the message may have arrived and must not be sent again", rep)
	}
}

func TestFlushRetriesAfterAConnectionFailure(t *testing.T) {
	w := newWorld(t, oneChannel)
	w.provision()
	w.tr.answer = func(Request) (Response, error) { return Response{}, ErrNotSent }
	w.queue(KindAskWaiting, "r", "p")
	if rep := w.flush(); rep.Failed != 1 || w.queued() != 1 {
		t.Errorf("report %+v", rep)
	}
}

func TestFlushQuietHours(t *testing.T) {
	doc := twoChannels + "quiet_hours: {from: '22:00', to: '07:00', allow: [secret_redacted]}\n"
	w := newWorld(t, doc)
	w.provision()
	w.clk.t = time.Date(2026, 12, 11, 23, 30, 0, 0, time.UTC)
	w.queue(KindAskWaiting, "r", "p")
	w.queue(KindSecretRedacted, "", "p")
	rep := w.flush()
	if rep.Held != 1 || rep.Sent != 2 {
		t.Fatalf("at night %+v", rep)
	}
	w.clk.t = time.Date(2026, 12, 12, 7, 0, 0, 0, time.UTC)
	if rep = w.flush(); rep.Sent != 1 || w.queued() != 0 {
		t.Errorf("in the morning %+v queued %d", rep, w.queued())
	}
}

func TestFlushMinWaitHoldsAnAskUntilItIsOldEnough(t *testing.T) {
	doc := strings.Replace(twoChannels, "ask_waiting: {to: [phone]}", "ask_waiting: {to: [phone], min_wait: 2m}", 1)
	w := newWorld(t, doc)
	w.provision()
	w.queue(KindAskWaiting, "r", "p")
	w.queue(KindSecretRedacted, "", "p")
	rep := w.flush()
	if rep.Held != 1 || rep.Sent != 2 || w.queued() != 1 {
		t.Fatalf("at once %+v queued %d", rep, w.queued())
	}
	w.clk.t = w.clk.t.Add(2 * time.Minute)
	if rep = w.flush(); rep.Sent != 1 || w.queued() != 0 {
		t.Errorf("after the wait %+v queued %d", rep, w.queued())
	}
}

func TestInQuietHours(t *testing.T) {
	cfg := mustConfig(t)
	at := func(h, m int) time.Time { return time.Date(2026, 3, 29, h, m, 0, 0, time.UTC) }
	tests := []struct {
		name string
		q    Quiet
		now  time.Time
		want bool
	}{
		{"inside the night", Quiet{From: "22:00", To: "07:00"}, at(23, 0), true},
		{"after midnight", Quiet{From: "22:00", To: "07:00"}, at(3, 0), true},
		{"start is inside", Quiet{From: "22:00", To: "07:00"}, at(22, 0), true},
		{"end is outside", Quiet{From: "22:00", To: "07:00"}, at(7, 0), false},
		{"day", Quiet{From: "22:00", To: "07:00"}, at(12, 0), false},
		{"same day span", Quiet{From: "12:00", To: "13:00"}, at(12, 30), true},
		{"same day span outside", Quiet{From: "12:00", To: "13:00"}, at(13, 0), false},
		{"equal ends mean always", Quiet{From: "08:00", To: "08:00"}, at(3, 0), true},
		{"broken times are never quiet", Quiet{From: "x", To: "y"}, at(3, 0), false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := InQuietHours(cfg, tc.q, tc.now); got != tc.want {
				t.Errorf("got %v", got)
			}
		})
	}
}

func TestInQuietHoursUsesTheWallClockAcrossASummerTimeChange(t *testing.T) {
	loc, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Skip("no time zone database")
	}
	cfg := mustConfig(t)
	q := Quiet{From: "22:00", To: "07:00"}
	// 29 March 2026: the clock jumps from 02:00 to 03:00.
	for _, at := range []time.Time{time.Date(2026, 3, 29, 1, 59, 0, 0, loc), time.Date(2026, 3, 29, 3, 0, 0, 0, loc), time.Date(2026, 3, 29, 6, 59, 0, 0, loc)} {
		if !InQuietHours(cfg, q, at) {
			t.Errorf("%v should be quiet", at)
		}
	}
	if InQuietHours(cfg, q, time.Date(2026, 3, 29, 7, 0, 0, 0, loc)) {
		t.Error("07:00 is the end")
	}
}

func TestFlushLock(t *testing.T) {
	w := newWorld(t, oneChannel)
	w.provision()
	w.queue(KindAskWaiting, "r", "p")
	_ = w.fs.WriteFile(w.dir+"/flush.lock", []byte("1"), 0o600)
	if rep := w.flush(); !rep.Busy || len(w.tr.requests) != 0 {
		t.Fatalf("a held lock must stop the flush: %+v", rep)
	}
	w.clk.Advance(w.cfg.Retry.LockStale + time.Second)
	if rep := w.flush(); rep.Busy || rep.Sent != 1 {
		t.Fatalf("a stale lock is taken over: %+v", rep)
	}
	if got := w.fs.names(w.dir); len(got) != 1 || got[0] != "state.json" {
		t.Errorf("the lock must be released: %v", got)
	}
}

func TestAnnouncementsAreSentOnce(t *testing.T) {
	w := newWorld(t, twoChannels)
	w.provision()
	end := w.clk.Now().Add(5 * time.Minute)
	ann := ReleaseAnnouncements(w.cfg, w.clk.Now(), 10*time.Minute, []ReleaseEnd{
		{ID: "a1", Project: "app", Expires: end},
		{ID: "a2", Project: "later", Expires: w.clk.Now().Add(3 * time.Hour)},
		{ID: "a3", Project: "gone", Expires: w.clk.Now().Add(-time.Minute)},
	})
	if len(ann) != 1 {
		t.Fatalf("announcements: %+v", ann)
	}
	if rep := w.flush(ann...); rep.Sent != 1 {
		t.Fatalf("first flush %+v", rep)
	}
	w.clk.Advance(time.Minute)
	ann = ReleaseAnnouncements(w.cfg, w.clk.Now(), 10*time.Minute, []ReleaseEnd{{ID: "a1", Project: "app", Expires: end}})
	if rep := w.flush(ann...); rep.Sent != 0 || len(w.tr.requests) != 1 {
		t.Errorf("announced twice: %+v", rep)
	}
}

func TestDamagedStateStartsAfresh(t *testing.T) {
	w := newWorld(t, oneChannel)
	w.provision()
	_ = w.fs.WriteFile(w.dir+"/state.json", []byte("{not json"), 0o600)
	w.queue(KindAskWaiting, "r", "p")
	rep := w.flush()
	if !rep.StateDamaged || rep.Sent != 1 {
		t.Errorf("report %+v", rep)
	}
	if rep = w.flush(); rep.StateDamaged {
		t.Error("the state was not rewritten")
	}
}

func TestTestMessageErrors(t *testing.T) {
	w := newWorld(t, strings.Replace(oneChannel, "enabled: true", "enabled: false", 1))
	if _, err := w.sender().Test(context.Background(), "none"); !errors.Is(err, ErrUnknownChannel) {
		t.Errorf("err = %v", err)
	}
	if _, err := w.sender().Test(context.Background(), "hook"); !errors.Is(err, ErrChannelDisabled) {
		t.Errorf("err = %v", err)
	}
}

func TestTestWithoutCredentialReportsIt(t *testing.T) {
	w := newWorld(t, oneChannel)
	res, err := w.sender().Test(context.Background(), "hook")
	if err != nil || res.Kind != ErrCredential || len(w.tr.requests) != 0 {
		t.Errorf("result %+v, %v", res, err)
	}
	st, _ := w.sender().Status()
	if !st.Channels[0].State.Dead {
		t.Error("a credential failure pauses the channel")
	}
}

func TestStatus(t *testing.T) {
	w := newWorld(t, twoChannels)
	w.queue(KindAskWaiting, "r", "p")
	st, err := w.sender().Status()
	if err != nil || st.Queued != 1 || len(st.Channels) != 2 {
		t.Fatalf("status %+v, %v", st, err)
	}
	if st.Channels[0].Name != "phone" || len(st.Channels[0].Kinds) != 3 || st.Channels[1].Name != "team" || len(st.Channels[1].Kinds) != 1 {
		t.Errorf("channels %+v", st.Channels)
	}
	if len(w.run.calls) != 0 {
		t.Error("status must not read a credential")
	}
}

func TestFlushNeverQuotesASecret(t *testing.T) {
	w := newWorld(t, oneChannel)
	w.provision()
	w.tr.answer = func(r Request) (Response, error) { return Response{}, errors.New("post " + r.URL + ": boom") }
	w.queue(KindAskWaiting, "r", "p")
	w.flush()
	for _, name := range w.fs.names(w.dir) {
		data, _ := w.fs.ReadFile(w.dir + "/" + name)
		if strings.Contains(string(data), "hook.example.test") {
			t.Errorf("%s holds the address", name)
		}
	}
	for _, name := range w.fs.names(w.dir + "/outbox") {
		data, _ := w.fs.ReadFile(w.dir + "/outbox/" + name)
		if strings.Contains(string(data), "hook.example.test") {
			t.Errorf("outbox file %s holds the address", name)
		}
	}
}
