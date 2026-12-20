package taint

import (
	"errors"
	"os"
	"strings"
	"testing"
	"time"
)

func TestClearIDRemovesStateAndEverySidecar(t *testing.T) {
	s := newStore(t)
	if err := s.Mark("s", Source{Kind: "web", Ref: "x.example", Tier: TierUntrusted}); err != nil {
		t.Fatal(err)
	}
	id := SessionID("s")
	for _, suffix := range defaults.Files.SidecarSuffixes {
		if err := os.WriteFile(s.sidecarPathByID(id, suffix), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.ClearID(id); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{s.pathByID(id), s.sidecarPathByID(id, ".fp"), s.sidecarPathByID(id, ".prov.json")} {
		if _, err := os.Lstat(p); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("%s survived: %v", p, err)
		}
	}
}

func TestClearIDRefusesAnythingButAFileID(t *testing.T) {
	s := newStore(t)
	for _, id := range []string{"", "s", "../x", strings.Repeat("A", 64), strings.Repeat("a", 63), strings.Repeat("g", 64)} {
		if err := s.ClearID(id); err == nil {
			t.Errorf("ClearID(%q) accepted a name that is no file id", id)
		}
	}
}

func TestReleaseByPrefix(t *testing.T) {
	s := newStore(t)
	for _, id := range []string{"one", "two"} {
		if err := s.Mark(id, Source{Kind: "web", Ref: "r", Tier: TierUntrusted}); err != nil {
			t.Fatal(err)
		}
	}
	one := SessionID("one")
	cases := []struct {
		name, ref string
		want      error
		cleared   bool
	}{
		{"too short", one[:8], nil, false},
		{"not hex", strings.Repeat("z", 32), nil, false},
		{"no state", SessionID("none")[:32], ErrNoSession, false},
		{"audit prefix", one[:32], nil, true},
		{"upper case prefix", strings.ToUpper(SessionID("two")[:32]), nil, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			id, err := s.Release(tc.ref)
			if tc.want != nil && !errors.Is(err, tc.want) {
				t.Fatalf("err = %v, want %v", err, tc.want)
			}
			if tc.cleared != (err == nil) {
				t.Fatalf("cleared = %v with err %v", tc.cleared, err)
			}
			if tc.cleared && id == "" {
				t.Error("no id returned")
			}
		})
	}
	if st, _ := s.Get("one"); st.Tainted {
		t.Error("session one is still tainted after its release")
	}
}

func TestReleaseRefusesAnAmbiguousPrefix(t *testing.T) {
	s := newStore(t)
	// Two files that share the first 16 digits cannot come from SHA-256 in a
	// test, so plant them by name.
	for _, name := range []string{strings.Repeat("a", 64), strings.Repeat("a", 16) + strings.Repeat("b", 48)} {
		if err := os.WriteFile(s.pathByID(name), []byte(`{"v":1}`), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.Release(strings.Repeat("a", 16)); !errors.Is(err, ErrAmbiguousSession) {
		t.Fatalf("err = %v", err)
	}
	for _, name := range []string{strings.Repeat("a", 64), strings.Repeat("a", 16) + strings.Repeat("b", 48)} {
		if _, err := os.Lstat(s.pathByID(name)); err != nil {
			t.Errorf("an ambiguous release removed %s", name)
		}
	}
}

func TestDescribePattern(t *testing.T) {
	cases := []struct {
		raw, canonical, typ string
		addrs               uint64
		first, last, domain string
	}{
		{" 10.66.66.0/24 ", "10.66.66.0/24", PatternCIDR, 256, "10.66.66.0", "10.66.66.255", ""},
		{"10.66.66.9/24", "10.66.66.0/24", PatternCIDR, 256, "10.66.66.0", "10.66.66.255", ""},
		{"192.168.1.20", "192.168.1.20", PatternIP, 1, "192.168.1.20", "192.168.1.20", ""},
		{"Git.Example.ORG", "git.example.org", PatternHost, 0, "", "", ""},
		{"*.Example.org", "*.example.org", PatternWildcard, 0, "", "", "example.org"},
		{"fd12:3456:789a::/48", "fd12:3456:789a::/48", PatternCIDR, 0, "", "", ""},
		{"::1", "::1", PatternIP, 0, "", "", ""},
	}
	for _, tc := range cases {
		got, err := DescribePattern(tc.raw)
		if err != nil {
			t.Fatalf("%q: %v", tc.raw, err)
		}
		if got.Canonical != tc.canonical || got.Type != tc.typ || got.Addresses != tc.addrs || got.First != tc.first || got.Last != tc.last || got.Domain != tc.domain {
			t.Errorf("%q: got %+v", tc.raw, got)
		}
	}
}

func TestDescribePatternRefusesWhatNewHostSetRefuses(t *testing.T) {
	cases := map[string]string{
		"*.dev": RefusedWildcardNarrow, "10.0.0.0/7": RefusedNetworkWide, "2001:db8::/15": RefusedNetworkWide,
		"10.66.66.0/33": RefusedBadNetwork, "bad_host": RefusedBadHost, "-x.example.org": RefusedBadHost,
	}
	for raw, code := range cases {
		_, err := DescribePattern(raw)
		var pe *PatternError
		if !errors.As(err, &pe) || pe.Code != code {
			t.Errorf("%q: err = %v, want code %s", raw, err, code)
		}
	}
	if _, err := DescribePattern("*"); err == nil {
		t.Error("a bare star was accepted")
	}
}

func TestCovering(t *testing.T) {
	existing := []string{"10.66.0.0/16", "*.example.org", "192.168.1.20", "git.other.net"}
	cases := map[string]string{
		"10.66.66.0/24":     "10.66.0.0/16",
		"10.66.0.4":         "10.66.0.0/16",
		"10.67.0.0/16":      "",
		"api.example.org":   "*.example.org",
		"example.org":       "",
		"*.api.example.org": "*.example.org",
		"*.example.net":     "",
		"192.168.1.0/24":    "",
		"10.66.0.0/16":      "", // equal is a duplicate, not covered
	}
	for raw, want := range cases {
		info, err := DescribePattern(raw)
		if err != nil {
			t.Fatal(err)
		}
		if got := Covering(existing, info); got != want {
			t.Errorf("Covering(%q) = %q, want %q", raw, got, want)
		}
	}
}

func TestMatchNamesThePattern(t *testing.T) {
	s, err := NewHostSet([]string{"10.66.0.0/16", "*.Example.org", "git.other.net", "192.0.2.7"})
	if err != nil {
		t.Fatal(err)
	}
	for host, want := range map[string]string{
		"10.66.4.4": "10.66.0.0/16", "a.example.org": "*.example.org", "git.other.net": "git.other.net", "192.0.2.7": "192.0.2.7",
	} {
		if got, ok := s.Match(host); !ok || got != want {
			t.Errorf("Match(%q) = %q, %v, want %q", host, got, ok, want)
		}
	}
	if _, ok := s.Match("example.org"); ok {
		t.Error("a wildcard matched its own domain")
	}
}

func TestTrustedUse(t *testing.T) {
	set, _ := NewHostSet([]string{"git.example.org", "10.66.0.0/16"})
	cmds := func(args ...string) []Invocation { return []Invocation{{Name: "curl", Args: args}} }
	cases := []struct {
		name string
		cmd  []Invocation
		want []string
	}{
		{"trusted url", cmds("https://git.example.org/x"), []string{"git.example.org"}},
		{"trusted address", cmds("http://10.66.1.2:8080/a"), []string{"10.66.0.0/16"}},
		{"mixed hosts taint, so nothing is used", cmds("https://git.example.org/x", "https://evil.example/y"), nil},
		{"no host", cmds("-s"), nil},
	}
	for _, tc := range cases {
		got := TrustedUse(tc.cmd, set)
		if strings.Join(got, ",") != strings.Join(tc.want, ",") {
			t.Errorf("%s: got %v, want %v", tc.name, got, tc.want)
		}
	}
	if got := TrustedUse(cmds("https://git.example.org/x"), HostSet{}); got != nil {
		t.Errorf("an empty set reported %v", got)
	}
	if p, ok := TrustedURLUse("https://git.example.org/a", set); !ok || p != "git.example.org" {
		t.Errorf("TrustedURLUse = %q, %v", p, ok)
	}
}

func TestRecordTrustedUseThrottlesAndSurvivesDamage(t *testing.T) {
	s := newStore(t)
	t0 := time.Date(2026, 12, 18, 10, 0, 0, 0, time.UTC)
	if err := s.RecordTrustedUse(t0, []string{"a.example.org"}); err != nil {
		t.Fatal(err)
	}
	// Within the gap nothing is written: the old time stays.
	if err := s.RecordTrustedUse(t0.Add(10*time.Second), []string{"a.example.org", "b.example.org"}); err != nil {
		t.Fatal(err)
	}
	got, err := s.TrustedUse()
	if err != nil || got["a.example.org"] != t0.UnixMilli() || got["b.example.org"] != t0.Add(10*time.Second).UnixMilli() {
		t.Fatalf("got %v, %v", got, err)
	}
	later := t0.Add(2 * defaults.Limits.TrustedUseGap)
	if err := s.RecordTrustedUse(later, []string{"a.example.org"}); err != nil {
		t.Fatal(err)
	}
	if got, _ = s.TrustedUse(); got["a.example.org"] != later.UnixMilli() {
		t.Errorf("a use after the gap was not recorded: %v", got)
	}
	// A damaged record is replaced by the next use, and reads as an error until then.
	path := s.dir + "/" + defaults.Files.TrustedUseName
	if err := os.WriteFile(path, []byte("not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := s.TrustedUse(); !errors.Is(err, ErrCorrupt) {
		t.Errorf("damage read as %v", err)
	}
	if err := s.RecordTrustedUse(later, []string{"c.example.org"}); err != nil {
		t.Fatal(err)
	}
	if got, err = s.TrustedUse(); err != nil || got["c.example.org"] == 0 {
		t.Errorf("after repair: %v, %v", got, err)
	}
}
