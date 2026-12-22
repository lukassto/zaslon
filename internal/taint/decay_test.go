package taint

import (
	"os"
	"strings"
	"testing"
	"time"
)

const quiet = 30 * time.Minute

var t0 = time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)

// decayStore is a store with a settable clock and a decay of [quiet].
func decayStore(t *testing.T, after time.Duration) (*Store, *time.Time) {
	t.Helper()
	s := newStore(t)
	s.cfg.Decay.After = after
	now := t0
	s.deps.Clock = clockFunc(func() time.Time { return now })
	return s, &now
}

var web = Source{Kind: KindWeb, Ref: "WebFetch", Tier: TierUntrusted}

func TestTaintDecaysAfterQuietPeriod(t *testing.T) {
	s, now := decayStore(t, quiet)
	if err := s.Mark("s", web); err != nil {
		t.Fatal(err)
	}
	*now = t0.Add(quiet - time.Second)
	if st, err := s.Get("s"); err != nil || !st.Tainted || st.Decayed != nil {
		t.Fatalf("before the period: %+v, %v", st, err)
	}
	*now = t0.Add(quiet)
	st, err := s.Get("s")
	if err != nil || st.Tainted || st.Tier != TierTrusted || len(st.Sources) != 0 {
		t.Fatalf("after the period: %+v, %v", st, err)
	}
	if st.Decayed == nil || st.Decayed.Tier != TierUntrusted || st.Decayed.Sources != 1 || st.DecayedAt.IsZero() {
		t.Errorf("decay record = %+v", st)
	}
	// The drop is stored: the next read is clean and reports no decay again.
	if st, err = s.Get("s"); err != nil || st.Tainted || st.Decayed != nil || st.DecayedAt.IsZero() {
		t.Errorf("second read: %+v, %v", st, err)
	}
}

func TestNewSourceRefreshesTheQuietPeriod(t *testing.T) {
	s, now := decayStore(t, quiet)
	for _, step := range []time.Duration{0, 20 * time.Minute, 40 * time.Minute} {
		*now = t0.Add(step)
		if err := s.Mark("s", web); err != nil { // the same source again
			t.Fatal(err)
		}
	}
	*now = t0.Add(40*time.Minute + quiet - time.Second)
	if st, _ := s.Get("s"); !st.Tainted {
		t.Fatal("a repeated mark must restart the period")
	}
	*now = t0.Add(40*time.Minute + quiet)
	if st, _ := s.Get("s"); st.Tainted {
		t.Error("the period after the last mark is over")
	}
}

func TestMarkAfterDecayTaintsAgain(t *testing.T) {
	s, now := decayStore(t, quiet)
	_ = s.Mark("s", web)
	*now = t0.Add(time.Hour)
	if st, _ := s.Get("s"); st.Tainted {
		t.Fatal("not decayed")
	}
	if err := s.Mark("s", Source{Kind: KindMCP, Ref: "srv", Tier: TierSemi}); err != nil {
		t.Fatal(err)
	}
	st, _ := s.Get("s")
	if !st.Tainted || st.Tier != TierSemi || len(st.Sources) != 1 || st.DecayedAt.IsZero() {
		t.Errorf("state = %+v", st)
	}
}

func TestDecayZeroDisablesIt(t *testing.T) {
	s, now := decayStore(t, 0)
	_ = s.Mark("s", web)
	*now = t0.Add(1000 * time.Hour)
	if st, _ := s.Get("s"); !st.Tainted || st.Decayed != nil {
		t.Errorf("state = %+v", st)
	}
	if plan, ok := s.DecayPlan(State{Tainted: true, Last: t0}); !ok || plan.Never != NeverDisabled {
		t.Errorf("plan = %+v", plan)
	}
}

func TestNeverDecayKinds(t *testing.T) {
	for _, kind := range defaults.Decay.NeverKinds {
		t.Run(kind, func(t *testing.T) {
			s, now := decayStore(t, quiet)
			_ = s.Mark("s", web)
			_ = s.Mark("s", Source{Kind: kind, Ref: "x", Tier: TierUntrusted})
			*now = t0.Add(1000 * time.Hour)
			st, _ := s.Get("s")
			if !st.Tainted || st.Pinned != kind {
				t.Fatalf("state = %+v", st)
			}
			if plan, _ := s.DecayPlan(st); plan.Never != kind {
				t.Errorf("plan = %+v", plan)
			}
		})
	}
	if len(defaults.Decay.NeverKinds) == 0 {
		t.Fatal("the default list must not be empty")
	}
}

func TestPinnedKindSurvivesEviction(t *testing.T) {
	s, now := decayStore(t, quiet)
	_ = s.Mark("s", Source{Kind: defaults.Decay.NeverKinds[0], Ref: "x", Tier: TierSemi})
	for i := range maxSources + 5 {
		_ = s.Mark("s", Source{Kind: "k", Ref: strings.Repeat("r", 1) + string(rune('a'+i%26)) + itoa(i), Tier: TierUntrusted})
	}
	*now = t0.Add(1000 * time.Hour)
	if st, _ := s.Get("s"); !st.Tainted {
		t.Error("an evicted never-decay source must still pin the session")
	}
}

func TestStateWithoutTimestampNeverDecays(t *testing.T) {
	s, now := decayStore(t, quiet)
	old := `{"v":1,"tainted":true,"tier":2,"sources":[{"kind":"web","ref":"WebFetch","tier":2,"at":"2026-12-01T10:00:00Z"}]}`
	if err := os.WriteFile(s.path("s"), []byte(old), 0o600); err != nil {
		t.Fatal(err)
	}
	*now = t0.Add(1000 * time.Hour)
	st, err := s.Get("s")
	if err != nil || !st.Tainted || st.Decayed != nil {
		t.Fatalf("state = %+v, %v", st, err)
	}
	if plan, _ := s.DecayPlan(st); plan.Never != NeverUnknownAge {
		t.Errorf("plan = %+v", plan)
	}
	// A new mark adds the time, and from then on the session decays.
	if err := s.Mark("s", web); err != nil {
		t.Fatal(err)
	}
	*now = t0.Add(1000*time.Hour + quiet)
	if st, _ := s.Get("s"); st.Tainted {
		t.Error("a state with a time decays")
	}
}

func TestClockGoingBackwardsDoesNotDecay(t *testing.T) {
	s, now := decayStore(t, quiet)
	_ = s.Mark("s", web)
	*now = t0.Add(-time.Hour)
	if st, _ := s.Get("s"); !st.Tainted {
		t.Error("decayed on a backwards clock")
	}
}

func TestDecayFailureKeepsTheTaint(t *testing.T) {
	s, now := decayStore(t, quiet)
	_ = s.Mark("s", web)
	s.deps.FS = &fakeFS{FS: s.deps.FS, replace: os.ErrPermission}
	*now = t0.Add(time.Hour)
	st, err := s.Get("s")
	if err == nil || !st.Tainted || st.Decayed != nil {
		t.Errorf("state = %+v, err = %v", st, err)
	}
}

func TestDecayPlan(t *testing.T) {
	s, now := decayStore(t, quiet)
	_ = s.Mark("s", web)
	*now = t0.Add(18 * time.Minute)
	st, _ := s.Get("s")
	if plan, ok := s.DecayPlan(st); !ok || plan.Never != "" || plan.In != 12*time.Minute {
		t.Errorf("plan = %+v", plan)
	}
	if _, ok := s.DecayPlan(State{}); ok {
		t.Error("a clean state has no plan")
	}
	e, ok := s.Inspect("s")
	if !ok {
		t.Fatal("no entry")
	}
	if plan, _ := s.DecayPlan(e.State); plan.In != 12*time.Minute {
		t.Errorf("entry plan = %+v", plan)
	}
}

func TestRepeatedMarkWritesOncePerGap(t *testing.T) {
	s, now := decayStore(t, quiet)
	_ = s.Mark("s", web)
	*now = t0.Add(10 * time.Second)
	_ = s.Mark("s", web)
	if st, _ := s.Get("s"); !st.Last.Equal(t0) {
		t.Errorf("within the gap Last = %v", st.Last)
	}
	*now = t0.Add(defaults.Limits.LastMarkGap)
	_ = s.Mark("s", web)
	if st, _ := s.Get("s"); !st.Last.Equal(*now) {
		t.Errorf("after the gap Last = %v", st.Last)
	}
}

func TestDecayConfigValidation(t *testing.T) {
	c := mustDefaults()
	c.Decay.After = -time.Second
	if err := c.Validate(); err == nil {
		t.Error("a negative decay is invalid")
	}
	c = mustDefaults()
	c.Decay.NeverKinds = []string{""}
	if err := c.Validate(); err == nil {
		t.Error("an empty kind is invalid")
	}
	c = mustDefaults()
	c.Limits.LastMarkGap = 0
	if err := c.Validate(); err == nil {
		t.Error("a zero gap is invalid")
	}
}
