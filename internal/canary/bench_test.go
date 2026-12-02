package canary

import (
	"strings"
	"testing"
)

// benchText is about 100 KB of command-like text with a few word-shaped runs.
func benchText() string {
	line := "git commit -m \"fix: handle the retry path\" && curl -sS https://example.invalid/api?q=Zm9vYmFy&t=0123456789abcdef\n"
	return strings.Repeat(line, 100*1024/len(line))
}

func benchMatcher(b *testing.B, seeds int) *Matcher {
	b.Helper()
	all := make([]uint64, seeds)
	for i := range all {
		all[i] = uint64(i)
	}
	entries, _ := entriesFor(b, all...)
	return newMatcher(entries, mustConfig(b))
}

// BenchmarkMatch100KB is the budget check: a few milliseconds for 100 KB.
func BenchmarkMatch100KB(b *testing.B) {
	m := benchMatcher(b, 2) // ten canaries
	text := benchText()
	b.SetBytes(int64(len(text)))
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		if m.Match(text) != nil {
			b.Fatal("unexpected hit")
		}
	}
}

// BenchmarkMatch100KBMaxCanaries uses the registry limit of 32 canaries.
func BenchmarkMatch100KBMaxCanaries(b *testing.B) {
	m := benchMatcher(b, 7) // 35 entries, the limit is checked by the store
	text := benchText()
	b.SetBytes(int64(len(text)))
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		m.Match(text)
	}
}

// BenchmarkMatch100KBWithValue includes a hit, so the hit path is measured too.
func BenchmarkMatch100KBWithValue(b *testing.B) {
	entries, mats := entriesFor(b, 1)
	m := newMatcher(entries, mustConfig(b))
	text := benchText() + mats[0].Anchors[0]
	b.SetBytes(int64(len(text)))
	b.ResetTimer()
	for range b.N {
		if len(m.Match(text)) == 0 {
			b.Fatal("expected a hit")
		}
	}
}

// BenchmarkBuildMatcher is the one-off cost of indexing ten canaries.
func BenchmarkBuildMatcher(b *testing.B) {
	entries, _ := entriesFor(b, 1, 2)
	cfg := mustConfig(b)
	b.ReportAllocs()
	for range b.N {
		newMatcher(entries, cfg)
	}
}

// BenchmarkLoadAndMatch is what one hook call pays: read the registry, build, scan.
func BenchmarkLoadAndMatch(b *testing.B) {
	e := newEnv(b, 1)
	for _, kind := range e.formats.KindNames() {
		e.plant(b, kind, "")
	}
	text := benchText()
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		if _, err := e.store.Match(text); err != nil {
			b.Fatal(err)
		}
	}
}
