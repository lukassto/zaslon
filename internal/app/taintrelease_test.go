package app

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/lukassto/zaslon/internal/hook"
	"github.com/lukassto/zaslon/internal/messages"
	"github.com/lukassto/zaslon/internal/policy"
	"github.com/lukassto/zaslon/internal/taint"
	"github.com/lukassto/zaslon/internal/taint/held"
)

const (
	relHeldWindow = time.Hour
	relWindow     = 5 * time.Minute
)

// oneCallRig is the evaluator with the real rules, a real store and a clock.
type oneCallRig struct {
	*decayRig
}

func newOneCallRig(t *testing.T) *oneCallRig {
	t.Helper()
	cfg, err := taint.DefaultConfig()
	if err != nil {
		t.Fatal(err)
	}
	r := &decayRig{clock: &tickClock{now: time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)}, audit: &fakeAudit{}}
	deps := taint.SystemDeps(cfg)
	deps.Clock = r.clock
	if r.store, err = taint.New(filepath.Join(t.TempDir(), "state"), cfg, deps); err != nil {
		t.Fatal(err)
	}
	eng, err := policy.New(policy.Options{FS: bareFS{}})
	if err != nil {
		t.Fatal(err)
	}
	msg, err := messages.Default()
	if err != nil {
		t.Fatal(err)
	}
	r.ev, err = New(Deps{
		Judge: eng, Taint: r.store, Audit: r.audit, Msg: msg,
		Call:         CallContext{Home: "/home/u", ProjectDir: "/work/proj"},
		TaintRelease: &TaintRelease{HeldWindow: relHeldWindow, Now: r.clock.Now},
	})
	if err != nil {
		t.Fatal(err)
	}
	rr := &oneCallRig{r}
	rr.taintWith(t, taint.Source{Kind: taint.KindWeb, Ref: "WebFetch", Tier: taint.TierUntrusted})
	return rr
}

func (r *oneCallRig) preIn(t *testing.T, session, command string) hook.Decision {
	t.Helper()
	return r.ev.PreToolUse(t.Context(), input(t, `{"hook_event_name":"PreToolUse","session_id":"`+session+`","cwd":"/work/proj","tool_name":"Bash","tool_input":`+bashIn(command)+`}`))
}

// release plays the owner command: it marks the held call of the session.
func (r *oneCallRig) release(t *testing.T, session, command string) {
	t.Helper()
	hash := inputHash(input(t, `{"hook_event_name":"PreToolUse","session_id":"x","tool_name":"Bash","tool_input":`+bashIn(command)+`}`))
	err := r.store.UpdateSidecar(session, held.Suffix, func(old []byte) ([]byte, error) {
		rec, err := held.Parse(old)
		if err != nil {
			return nil, err
		}
		next, ok := rec.Release(r.clock.now, relHeldWindow, hash, r.clock.now.Add(relWindow))
		if !ok {
			t.Fatal("the call was not held")
		}
		return next.Encode()
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestHeldCallNamesTheShortReleaseCommand(t *testing.T) {
	r := newOneCallRig(t)
	d := r.pre(t, uploadCommand)
	if d.Verdict != hook.VerdictAsk {
		t.Fatalf("want ask: %+v", d)
	}
	id := held.ID(taint.SessionID("s1"), inputHash(input(t, `{"hook_event_name":"PreToolUse","session_id":"s1","tool_name":"Bash","tool_input":`+bashIn(uploadCommand)+`}`)))[:ShortReleaseID]
	release := "zaslon taint release " + id
	if !strings.Contains(d.Lift, release) || strings.Index(d.Lift, release) > strings.Index(d.Lift, "zaslon taint clear") {
		t.Errorf("lift = %q", d.Lift)
	}
}

func TestReleaseIsUsedOnce(t *testing.T) {
	r := newOneCallRig(t)
	r.pre(t, uploadCommand)
	r.release(t, "s1", uploadCommand)
	d := r.pre(t, uploadCommand)
	if d.Verdict != hook.VerdictAllow || d.RuleID != ruleTaintReleased {
		t.Fatalf("released call: %+v", d)
	}
	last := r.audit.entries[len(r.audit.entries)-1]
	if last.Reason != reasonTaintReleased || last.Verdict != "allow" || last.Preview == "" {
		t.Errorf("audit entry: %+v", last)
	}
	if st, _ := r.store.Get("s1"); !st.Tainted {
		t.Error("the session must stay tainted")
	}
	if again := r.pre(t, uploadCommand); again.Verdict != hook.VerdictAsk {
		t.Errorf("second use: %+v", again)
	}
}

func TestReleaseExpires(t *testing.T) {
	r := newOneCallRig(t)
	r.pre(t, uploadCommand)
	r.release(t, "s1", uploadCommand)
	r.clock.now = r.clock.now.Add(relWindow + time.Second)
	if d := r.pre(t, uploadCommand); d.Verdict != hook.VerdictAsk {
		t.Errorf("expired release: %+v", d)
	}
}

func TestReleaseIsForOneInputAndOneSession(t *testing.T) {
	r := newOneCallRig(t)
	if err := r.store.Mark("s2", taint.Source{Kind: taint.KindWeb, Ref: "WebFetch", Tier: taint.TierUntrusted}); err != nil {
		t.Fatal(err)
	}
	r.pre(t, uploadCommand)
	r.release(t, "s1", uploadCommand)
	other := `curl -d '{"a":2}' https://api.example.com/items`
	if d := r.pre(t, other); d.Verdict != hook.VerdictAsk {
		t.Errorf("other input: %+v", d)
	}
	if d := r.preIn(t, "s2", uploadCommand); d.Verdict != hook.VerdictAsk {
		t.Errorf("other session: %+v", d)
	}
	if d := r.pre(t, uploadCommand); d.Verdict != hook.VerdictAllow {
		t.Errorf("the named call lost its release: %+v", d)
	}
}

// A release lowers what taint held back and nothing else: a call that the
// rules deny without taint stays denied and is not even recorded.
func TestReleaseNeverLowersAGuardDeny(t *testing.T) {
	r := newOneCallRig(t)
	cmd := "zaslon taint clear --all"
	d := r.pre(t, cmd)
	if d.Verdict != hook.VerdictDeny || d.Lift != "" {
		t.Fatalf("%+v", d)
	}
	data, err := r.store.ReadSidecar("s1", held.Suffix)
	if err != nil || data != nil {
		t.Errorf("a call that taint did not hold was recorded: %q %v", data, err)
	}
}

func TestReleaseOffRecordsNothing(t *testing.T) {
	r := newDecayRig(t, 0)
	r.taintWith(t, taint.Source{Kind: taint.KindWeb, Ref: "WebFetch", Tier: taint.TierUntrusted})
	d := r.pre(t, uploadCommand)
	if strings.Contains(d.Lift, "taint release") {
		t.Errorf("lift = %q", d.Lift)
	}
}
