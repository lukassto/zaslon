package bundle

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"path/filepath"
	"testing"
	"time"

	"github.com/lukassto/zaslon/internal/audit"
	"github.com/lukassto/zaslon/internal/audit/anchor"
)

var anchorTime = time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)

type testSigner struct{ priv ed25519.PrivateKey }

func (s testSigner) Public() ed25519.PublicKey       { return s.priv.Public().(ed25519.PublicKey) }
func (s testSigner) Sign(msg []byte) ([]byte, error) { return ed25519.Sign(s.priv, msg), nil }
func (s testSigner) pubHex() string                  { return hex.EncodeToString(s.Public()) }
func newSigner(tb testing.TB) testSigner {
	tb.Helper()
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		tb.Fatal(err)
	}
	return testSigner{priv}
}

// world is a log of 12 entries with anchors at 6 and 12.
type world struct {
	path    string
	entries []audit.Entry
	anchors []anchor.Anchor
	signer  testSigner
	cfg     Config
}

func newWorld(tb testing.TB) world {
	tb.Helper()
	w := world{path: filepath.Join(tb.TempDir(), "audit.jsonl"), signer: newSigner(tb)}
	var err error
	if w.cfg, err = DefaultConfig(); err != nil {
		tb.Fatal(err)
	}
	// A stepping clock gives every entry its own time. With the wall clock two
	// entries can share one (Windows ticks coarsely), and a kept entry would then
	// show the time of an omitted one.
	acfg0, err := audit.DefaultConfig()
	if err != nil {
		tb.Fatal(err)
	}
	deps := audit.SystemDeps(acfg0)
	deps.Clock = &stepClock{at: time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)}
	l, err := audit.New(w.path, acfg0, deps)
	if err != nil {
		tb.Fatal(err)
	}
	for i := range 12 {
		e := audit.Entry{Event: "pre", Tool: "Bash", Verdict: "ask", Rule: "rule-a", Project: "/work/proj", ZaslonVersion: "9.9.9", InputSHA256: audit.HashInput([]byte{byte(i)})}
		if i%3 == 0 {
			e.Verdict, e.Rule, e.Preview = "deny", "rule-b", "git push --force origin main"
		}
		if err := l.Append(e); err != nil {
			tb.Fatal(err)
		}
	}
	if _, err := audit.Scan(w.path, func(e audit.Entry) { w.entries = append(w.entries, e) }); err != nil {
		tb.Fatal(err)
	}
	acfg, err := anchor.DefaultConfig()
	if err != nil {
		tb.Fatal(err)
	}
	prev := audit.Genesis
	for _, n := range []int{6, 12} {
		a, err := anchor.Make(acfg, anchor.Head{Count: n, Hash: w.entries[n-1].Hash}, prev, time.Date(2026, 12, 1, 10, n, 0, 0, time.UTC), w.signer)
		if err != nil {
			tb.Fatal(err)
		}
		w.anchors, prev = append(w.anchors, a), a.Hash
	}
	return w
}

// build exports the entries for which pick is true.
func (w world) build(tb testing.TB, pick func(int, audit.Entry) bool) (Document, error) {
	tb.Helper()
	i := 0
	b := NewBuilder(w.cfg, w.anchors, func(e audit.Entry) bool { i++; return pick(i, e) })
	for _, e := range w.entries {
		b.Visit(e)
	}
	return b.Finish(Meta{Now: time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC), TimeLayout: time.RFC3339Nano, ZaslonVersion: "9.9.9", Filter: map[string]string{"verdict": "deny"}})
}

// valid is a bundle of the entries 2 and 4 that the anchor at 6 covers: entry
// 3 in between and 5 and 6 after them are only commitments.
func (w world) valid(tb testing.TB) (Document, []byte) {
	tb.Helper()
	d, err := w.build(tb, func(n int, _ audit.Entry) bool { return n == 2 || n == 4 })
	if err != nil {
		tb.Fatal(err)
	}
	raw, err := Encode(d)
	if err != nil {
		tb.Fatal(err)
	}
	return d, raw
}

func codes(r Result) []string {
	out := make([]string, len(r.Problems))
	for i, p := range r.Problems {
		out[i] = p.Code
	}
	return out
}

// stepClock moves one second forward on every reading.
type stepClock struct{ at time.Time }

func (c *stepClock) Now() time.Time {
	c.at = c.at.Add(time.Second)
	return c.at
}
