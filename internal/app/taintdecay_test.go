package app

import (
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/lukassto/zaslon/internal/hook"
	"github.com/lukassto/zaslon/internal/messages"
	"github.com/lukassto/zaslon/internal/policy"
	"github.com/lukassto/zaslon/internal/taint"
)

// uploadCommand is the one the network rules ask about only in a tainted session.
const uploadCommand = `curl -d '{"a":1}' https://api.example.com/items`

type tickClock struct{ now time.Time }

func (c *tickClock) Now() time.Time { return c.now }

// decayRig is the evaluator with the real rules, a real taint store and a
// clock the test moves.
type decayRig struct {
	ev    *Evaluator
	store *taint.Store
	clock *tickClock
	audit *fakeAudit
}

func newDecayRig(t *testing.T, after time.Duration) *decayRig {
	t.Helper()
	cfg, err := taint.DefaultConfig()
	if err != nil {
		t.Fatal(err)
	}
	cfg.Decay.After = after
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
	r.ev, err = New(Deps{Judge: eng, Taint: r.store, Audit: r.audit, Msg: msg, Call: CallContext{Home: "/home/u", ProjectDir: "/work/proj"}})
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func (r *decayRig) pre(t *testing.T, command string) hook.Decision {
	t.Helper()
	return r.ev.PreToolUse(t.Context(), input(t, `{"hook_event_name":"PreToolUse","session_id":"s1","cwd":"/work/proj","tool_name":"Bash","tool_input":`+bashIn(command)+`}`))
}

func (r *decayRig) taintWith(t *testing.T, src taint.Source) {
	t.Helper()
	if err := r.store.Mark("s1", src); err != nil {
		t.Fatal(err)
	}
}

// TestTaintedBarDropsAfterDecay uses an upload, which the network rules let
// through in a clean session and ask about in a tainted one.
func TestTaintedBarDropsAfterDecay(t *testing.T) {
	web := taint.Source{Kind: taint.KindWeb, Ref: "WebFetch", Tier: taint.TierUntrusted}

	clean := newDecayRig(t, 30*time.Minute)
	want := clean.pre(t, uploadCommand)
	if want.Verdict != hook.VerdictAllow {
		t.Fatalf("a clean session must allow %q: %+v", uploadCommand, want)
	}

	r := newDecayRig(t, 30*time.Minute)
	r.taintWith(t, web)
	if d := r.pre(t, uploadCommand); d.Verdict != hook.VerdictAsk {
		t.Fatalf("tainted: got %+v, want ask", d)
	}
	r.clock.now = r.clock.now.Add(29 * time.Minute)
	if d := r.pre(t, uploadCommand); d.Verdict != hook.VerdictAsk {
		t.Fatalf("inside the quiet period: got %+v, want ask", d)
	}
	r.taintWith(t, web) // a new fetch restarts the period
	r.clock.now = r.clock.now.Add(29 * time.Minute)
	if d := r.pre(t, uploadCommand); d.Verdict != hook.VerdictAsk {
		t.Fatalf("after a refresh: got %+v, want ask", d)
	}
	r.clock.now = r.clock.now.Add(time.Minute)
	if d := r.pre(t, uploadCommand); d.Verdict != want.Verdict || d.RuleID != want.RuleID {
		t.Fatalf("after decay: got %+v, want the clean verdict %+v", d, want)
	}
	var events int
	for _, e := range r.audit.entries {
		if e.Event == eventTaintDecay {
			events++
			if e.Reason != reasonQuietPeriod || e.Preview != "tier:untrusted" || e.Session != "s1" {
				t.Errorf("decay entry = %+v", e)
			}
		}
	}
	if events != 1 {
		t.Errorf("%d decay events, want 1", events)
	}
}

func TestSevereSourcesKeepTheBar(t *testing.T) {
	for _, kind := range []string{sourceKindSessionSecret, sourceKindCanary, sourceKindHidden} {
		t.Run(kind, func(t *testing.T) {
			r := newDecayRig(t, 30*time.Minute)
			r.taintWith(t, taint.Source{Kind: kind, Ref: "x", Tier: taint.TierUntrusted})
			r.clock.now = r.clock.now.Add(24 * time.Hour)
			if d := r.pre(t, uploadCommand); d.Verdict != hook.VerdictAsk {
				t.Errorf("got %+v, want ask", d)
			}
		})
	}
}

func TestDecayZeroKeepsTheBar(t *testing.T) {
	r := newDecayRig(t, 0)
	r.taintWith(t, taint.Source{Kind: taint.KindWeb, Ref: "WebFetch", Tier: taint.TierUntrusted})
	r.clock.now = r.clock.now.Add(24 * time.Hour)
	if d := r.pre(t, uploadCommand); d.Verdict != hook.VerdictAsk {
		t.Errorf("got %+v, want ask", d)
	}
}

// TestNeverDecayKindsCoverTheSevereSources keeps the data list in step with the
// kinds this package marks for a secret egress, a canary and hidden text.
func TestNeverDecayKindsCoverTheSevereSources(t *testing.T) {
	cfg, err := taint.DefaultConfig()
	if err != nil {
		t.Fatal(err)
	}
	for _, kind := range []string{sourceKindSessionSecret, sourceKindCanary, sourceKindHidden} {
		if !slices.Contains(cfg.Decay.NeverKinds, kind) {
			t.Errorf("%q is missing from decay.never_kinds in taint.yaml", kind)
		}
	}
}
