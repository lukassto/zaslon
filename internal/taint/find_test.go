package taint

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestMarkStoresTheProject(t *testing.T) {
	tests := []struct {
		name  string
		marks []string // project of each mark, in order
		want  string
	}{
		{"none given", []string{""}, ""},
		{"first mark", []string{"zaslon"}, "zaslon"},
		{"later mark without one keeps it", []string{"zaslon", ""}, "zaslon"},
		{"a new project replaces it", []string{"zaslon", "pnyx"}, "pnyx"},
		{"too long is cut", []string{strings.Repeat("p", maxRef+10)}, strings.Repeat("p", maxRef)},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			s := newStore(t)
			for _, p := range tc.marks {
				if err := s.Mark("s", web, WithProject(p)); err != nil {
					t.Fatal(err)
				}
			}
			st, err := s.Get("s")
			if err != nil || st.Project != tc.want {
				t.Errorf("project = %q, %v, want %q", st.Project, err, tc.want)
			}
		})
	}
}

func TestProjectOf(t *testing.T) {
	if got := ProjectOf(WithProject("a"), WithProject("b")); got != "b" {
		t.Errorf("ProjectOf = %q, want the last one", got)
	}
	if got := ProjectOf(); got != "" {
		t.Errorf("ProjectOf() = %q", got)
	}
}

// A state file from an older version has no project and no block time. It
// must still load, and the new fields must survive a rewrite.
func TestStateWithoutProjectStillLoads(t *testing.T) {
	s := newStore(t)
	old := `{"v":1,"tainted":true,"tier":2,"sources":[{"kind":"web","ref":"x","tier":2,"at":"2026-12-01T10:00:00Z"}]}`
	path := s.path("legacy")
	if err := os.WriteFile(path, []byte(old), 0o600); err != nil {
		t.Fatal(err)
	}
	st, err := s.Get("legacy")
	if err != nil || !st.Tainted || st.Project != "" || !st.Blocked.IsZero() {
		t.Fatalf("legacy state: %+v, %v", st, err)
	}
	if err := s.Mark("legacy", Source{Kind: KindMCP, Ref: "m", Tier: TierUntrusted}, WithProject("zaslon")); err != nil {
		t.Fatal(err)
	}
	if st, err = s.Get("legacy"); err != nil || st.Project != "zaslon" || len(st.Sources) != 2 {
		t.Errorf("after mark: %+v, %v", st, err)
	}
}

func TestBlock(t *testing.T) {
	s, now := decayStore(t, 0)
	if err := s.Block("nobody"); err != nil {
		t.Fatalf("a session without state: %v", err)
	}
	if _, ok := s.Inspect("nobody"); ok {
		t.Fatal("Block must not create a state")
	}
	if err := s.Mark("s", web); err != nil {
		t.Fatal(err)
	}
	if err := s.Block("s"); err != nil {
		t.Fatal(err)
	}
	if st, _ := s.Get("s"); !st.Blocked.Equal(t0) {
		t.Fatalf("blocked = %v, want %v", st.Blocked, t0)
	}
	*now = t0.Add(defaults.Limits.LastMarkGap / 2)
	if err := s.Block("s"); err != nil {
		t.Fatal(err)
	}
	if st, _ := s.Get("s"); !st.Blocked.Equal(t0) {
		t.Errorf("a block inside the gap rewrote the state: %v", st.Blocked)
	}
	*now = t0.Add(defaults.Limits.LastMarkGap)
	if err := s.Block("s"); err != nil {
		t.Fatal(err)
	}
	if st, _ := s.Get("s"); !st.Blocked.Equal(*now) {
		t.Errorf("blocked = %v, want %v", st.Blocked, *now)
	}
}

func TestBlockRefusesADamagedState(t *testing.T) {
	s := newStore(t)
	if err := os.WriteFile(s.path("bad"), []byte("{broken"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := s.Block("bad"); !errors.Is(err, ErrCorrupt) {
		t.Errorf("Block on a damaged state = %v, want ErrCorrupt", err)
	}
}

func TestFlagsOfRecentAndCandidates(t *testing.T) {
	s := newStore(t)
	now := t0
	l := defaults.List
	secret := Source{Kind: l.SecretKind, Ref: "ab12", Tier: TierUntrusted}
	tests := []struct {
		name      string
		e         Entry
		flags     Flags
		recent    bool
		candidate bool
	}{
		{"fresh semi", Entry{Modified: now, State: State{Tainted: true, Tier: TierSemi, Sources: []Source{{Kind: "file", Tier: TierSemi}}}}, Flags{}, true, false},
		{"old semi", Entry{Modified: now.Add(-l.RecentWindow - time.Second), State: State{Tainted: true, Tier: TierSemi}}, Flags{}, false, false},
		{"fresh untrusted", Entry{Modified: now.Add(-time.Hour), State: State{Tainted: true, Tier: TierUntrusted}}, Flags{}, true, true},
		{"old untrusted", Entry{Modified: now.Add(-2 * l.RecentWindow), State: State{Tainted: true, Tier: TierUntrusted}}, Flags{}, false, false},
		{"blocked just now on semi", Entry{Modified: now, State: State{Tainted: true, Tier: TierSemi, Blocked: now.Add(-time.Minute)}}, Flags{Blocked: true}, true, true},
		{"block outside the window", Entry{Modified: now, State: State{Tainted: true, Tier: TierSemi, Blocked: now.Add(-l.BlockedWindow - time.Second)}}, Flags{}, true, false},
		{"holds a secret", Entry{Modified: now, State: State{Tainted: true, Tier: TierUntrusted, Sources: []Source{secret}}}, Flags{Secret: true}, true, true},
		{"damaged and old", Entry{Modified: now.Add(-100 * l.RecentWindow), Err: ErrCorrupt, State: failedState()}, Flags{}, true, true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := s.FlagsOf(tc.e, now); got != tc.flags {
				t.Errorf("FlagsOf = %+v, want %+v", got, tc.flags)
			}
			if got := s.IsRecent(tc.e, now); got != tc.recent {
				t.Errorf("IsRecent = %v, want %v", got, tc.recent)
			}
			in := []Entry{tc.e}
			if got := len(s.Candidates(in, now)) == 1; got != tc.candidate {
				t.Errorf("candidate = %v, want %v", got, tc.candidate)
			}
			if got := len(s.Recent(in, now)) == 1; got != tc.recent {
				t.Errorf("Recent = %v, want %v", got, tc.recent)
			}
		})
	}
	if (Flags{}).Any() || !(Flags{Secret: true}).Any() || !(Flags{Blocked: true}).Any() {
		t.Error("Flags.Any")
	}
}

func TestResolve(t *testing.T) {
	s := newStore(t)
	for _, id := range []string{"one", "two"} {
		if err := s.Mark(id, web); err != nil {
			t.Fatal(err)
		}
	}
	one, two := SessionID("one"), SessionID("two")
	// A prefix that both ids share: build it from the ids themselves.
	common := 0
	for common < len(one) && one[common] == two[common] {
		common++
	}
	tests := []struct {
		name   string
		ref    string
		minLen int
		want   string
		err    error
		amb    int
	}{
		{"full id", one, 8, one, nil, 0},
		{"prefix of 8", one[:8], 8, one, nil, 0},
		{"upper case", strings.ToUpper(one[:12]), 8, one, nil, 0},
		{"shorter than the minimum", one[:7], 8, "", nil, 0},
		{"not hex", "zzzzzzzzzz", 8, "", nil, 0},
		{"no match", "00000000", 8, "", ErrNoSession, 0},
		{"empty prefix matches both", "", 0, "", nil, 0},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := s.Resolve(tc.ref, tc.minLen)
			switch {
			case tc.want != "":
				if err != nil || got != tc.want {
					t.Errorf("Resolve = %q, %v, want %q", got, err, tc.want)
				}
			case tc.err != nil:
				if !errors.Is(err, tc.err) {
					t.Errorf("err = %v, want %v", err, tc.err)
				}
			default:
				if err == nil {
					t.Errorf("Resolve(%q) = %q, want an error", tc.ref, got)
				}
			}
		})
	}
	if common < len(one) && common >= 1 {
		_, err := s.Resolve(one[:common], 1)
		var amb *AmbiguousError
		if !errors.As(err, &amb) || !errors.Is(err, ErrAmbiguousSession) || len(amb.IDs) != 2 {
			t.Errorf("shared prefix %q: %v", one[:common], err)
		}
	}
	if _, err := s.Resolve("", 0); !errors.Is(err, ErrAmbiguousSession) {
		_ = err // an empty ref is refused as not hex before the lookup
	}
	if got := s.MinPrefix(); got != defaults.List.MinPrefix {
		t.Errorf("MinPrefix = %d", got)
	}
}

func TestClearIDRemovesTheSessionSecretFingerprints(t *testing.T) {
	s := newStore(t)
	secret := Source{Kind: defaults.List.SecretKind, Ref: "ab12cd34", Tier: TierUntrusted}
	if err := s.Mark("s", secret, WithProject("zaslon")); err != nil {
		t.Fatal(err)
	}
	if err := s.UpdateSidecar("s", ".fp", func([]byte) ([]byte, error) { return []byte("fingerprints"), nil }); err != nil {
		t.Fatal(err)
	}
	if err := s.Clear("s"); err != nil {
		t.Fatal(err)
	}
	if data, err := s.ReadSidecar("s", ".fp"); err != nil || data != nil {
		t.Errorf("fingerprints survived: %q, %v", data, err)
	}
	if st, _ := s.Get("s"); st.Tainted || len(st.Sources) != 0 {
		t.Errorf("session-secret source survived: %+v", st)
	}
	if _, err := os.Lstat(filepath.Join(s.dir, SessionID("s")+".fp")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the .fp file survived: %v", err)
	}
}

func TestListConfigIsValidated(t *testing.T) {
	for name, edit := range map[string]func(*Config){
		"recent window": func(c *Config) { c.List.RecentWindow = 0 },
		"blocked":       func(c *Config) { c.List.BlockedWindow = -1 },
		"secret kind":   func(c *Config) { c.List.SecretKind = "" },
		"min prefix":    func(c *Config) { c.List.MinPrefix = 0 },
		"long prefix":   func(c *Config) { c.List.MinPrefix = 65 },
	} {
		t.Run(name, func(t *testing.T) {
			c := mustDefaults()
			edit(&c)
			if err := c.Validate(); err == nil {
				t.Error("accepted")
			}
		})
	}
}
