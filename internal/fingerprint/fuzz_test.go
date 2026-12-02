package fingerprint

import (
	"slices"
	"strings"
	"testing"
)

// FuzzCheck searches arbitrary text for a fingerprinted value. The scanner
// must never panic, and a text that holds the value verbatim must find it,
// however much hostile padding surrounds it.
func FuzzCheck(f *testing.F) {
	const secret = "Zk3vQ9mXw2LpR7tYb5NcH8dJ4sF6gA1e"
	for _, s := range []string{"", secret, "x" + secret + "y", secret[:10], "\xff" + secret, strings.Repeat("a", 5000)} {
		f.Add(s, s)
	}
	m, _, cfg := newMatcher(f, secret)
	f.Fuzz(func(t *testing.T, before, after string) {
		if len(before)+len(after)+len(secret) > cfg.Limits.MaxText {
			return
		}
		ids := m.Check(before + secret + after)
		if len(ids) == 0 {
			t.Fatalf("value not found between %q and %q", before, after)
		}
		if !slices.IsSorted(ids) {
			t.Fatalf("ids are not sorted: %v", ids)
		}
		_ = m.Check(before, after)
	})
}

// FuzzUnmarshal feeds arbitrary bytes as a stored set. A state file is
// writable by whoever can write the state directory, so loading must never
// panic and must refuse anything but a usable set.
func FuzzUnmarshal(f *testing.F) {
	cfg := testConfig(f)
	for _, s := range []string{"", "null", "{}", "[", `{"v":1}`, `{"v":1,"key":"AAAA","entries":[{"len":0}]}`} {
		f.Add([]byte(s))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		s, err := Unmarshal(data, cfg)
		if err == nil && s == nil {
			t.Fatal("nil set without an error")
		}
	})
}
