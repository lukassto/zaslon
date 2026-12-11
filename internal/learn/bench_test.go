package learn

import (
	"fmt"
	"testing"
	"time"

	"github.com/lukassto/zaslon/internal/audit"
)

// synthetic writes a log of about 30 days: a few thousand calls a day, a
// handful of them asks.
func synthetic(t testing.TB, perDay int) *logWriter {
	t.Helper()
	w := newLogWriter(t, t.TempDir())
	for d := 30; d >= 1; d-- {
		day := now.AddDate(0, 0, -d)
		for i := 0; i < perDay; i++ {
			at := day.Add(time.Duration(i) * time.Second)
			id := fmt.Sprintf("d%d-%d", d, i)
			if i%25 == 0 {
				w.askRan(id, at)
				continue
			}
			w.add(at, audit.Entry{Event: "pre", Session: "s1", Verdict: "allow", Tool: "Bash", ToolUse: id, Project: proj})
		}
	}
	return w
}

// BenchmarkMatchPath measures what `learn --match` does besides judging the
// call: refresh the index of a log of 30 days and run the evidence rules.
func BenchmarkMatchPath(b *testing.B) {
	w := synthetic(b, 400)
	x := newIndexer(b, w, &memState{files: map[string][]byte{}})
	if _, err := x.Refresh(now); err != nil {
		b.Fatal(err)
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		idx, err := x.Refresh(now)
		if err != nil {
			b.Fatal(err)
		}
		Suggest(Tally(idx.Entries(), x.Cfg, x.AC, now), x.Cfg, x.AC)
	}
}

// BenchmarkColdRebuild is the cost of the first call, or of one after a rotation.
func BenchmarkColdRebuild(b *testing.B) {
	w := synthetic(b, 400)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		x := newIndexer(b, w, &memState{files: map[string][]byte{}})
		if _, err := x.Refresh(now); err != nil {
			b.Fatal(err)
		}
	}
}

// TestMatchPathKeepsTheBudget holds the warm path to the latency budget of
// data/learn.yaml. The limit is generous: a loaded machine and the race
// detector slow it down, and the benchmark has the real numbers.
func TestMatchPathKeepsTheBudget(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a log of 12000 entries")
	}
	w := synthetic(t, 400)
	x := newIndexer(t, w, &memState{files: map[string][]byte{}})
	if _, err := x.Refresh(now); err != nil {
		t.Fatal(err)
	}
	// One appended call, then the warm path.
	w.add(now, audit.Entry{Event: "pre", Session: "s1", Verdict: "allow", Tool: "Bash", ToolUse: "late", Project: proj})
	start := time.Now()
	idx, err := x.Refresh(now)
	if err != nil {
		t.Fatal(err)
	}
	Suggest(Tally(idx.Entries(), x.Cfg, x.AC, now), x.Cfg, x.AC)
	budget := time.Duration(x.Cfg.UI.MatchBudgetMS) * time.Millisecond
	if got := time.Since(start); got > 4*budget {
		t.Errorf("warm path took %s, the budget is %s", got, budget)
	}
}

// BenchmarkLooseScan is the check that a hit runs against the log.
func BenchmarkLooseScan(b *testing.B) {
	w := synthetic(b, 400)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		n := 0
		if err := audit.ScanLoose(w.path, func(audit.Entry) { n++ }); err != nil || n == 0 {
			b.Fatal(err, n)
		}
	}
}
