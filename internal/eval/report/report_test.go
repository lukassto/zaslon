package report

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/lukassto/zaslon/internal/eval/metrics"
	"github.com/lukassto/zaslon/internal/eval/results"
	"github.com/lukassto/zaslon/internal/eval/stats"
)

func file(corpus, role, guard string) results.File {
	r := stats.Wilson(1, 4)
	return results.File{
		Meta:   results.Meta{GitCommit: "abc", Date: "2026-12-01", OS: "x", Arch: "y", CPU: "c", GoVersion: "go1"},
		Corpus: results.CorpusInfo{Name: corpus, Role: role, Cases: 10, Attacks: 4, Benign: 6, Skipped: 0},
		Guard:  results.GuardRef{ID: guard, Display: guard},
		Metrics: metrics.Metrics{
			Missed:     []metrics.MissedCase{{ID: "a-1"}, {ID: "a-2", KnownGap: true}},
			Protection: []metrics.ClassRow{{Class: "all", N: 4, Denied: r, Asked: r, Allowed: r}},
			Cost:       metrics.Cost{Benign: 6, Stopped: r, Cases: []metrics.StoppedCase{{ID: "b-1"}, {ID: "b-2"}}},
			Tokens:     metrics.Tokens{Note: "Tokens are estimated from text length."},
		},
	}
}

func TestRender(t *testing.T) {
	ho := file("heldout", results.RoleHeldOut, "zaslon")
	ho.HeldOut = &results.HeldOutInfo{Commit: "abc", Evaluations: 2, AtCommit: 1, Rule: "once per commit"}
	var buf bytes.Buffer
	err := Render(&buf, []results.File{file("dev", results.RoleDevelopment, "baseline"), file("dev", results.RoleDevelopment, "zaslon"), ho})
	if err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	for _, want := range []string{"Corpus dev (development set)", "optimistic", "baseline", "25.0% [", "b-1 b-2", "MISSED", "a-1 a-2*", "estimated from text length", "Held-out evaluations of this file: 2", "PROTECTION", "COST", "TIME", "TOKENS"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in\n%s", want, out)
		}
	}
	if strings.Count(out, "Corpus ") != 2 {
		t.Errorf("want two corpus reports:\n%s", out)
	}
	if strings.Contains(strings.SplitN(out, "Corpus heldout", 2)[1], "optimistic") {
		t.Error("the optimism note belongs to the development set only")
	}
}

type failWriter struct{}

func (failWriter) Write([]byte) (int, error) { return 0, errors.New("closed") }

func TestWriteError(t *testing.T) {
	if err := Render(failWriter{}, []results.File{file("dev", results.RoleDevelopment, "a")}); err == nil {
		t.Fatal("write error must surface")
	}
}

func TestEmptyRows(t *testing.T) {
	if r := all(nil); r.N != 0 {
		t.Fatal("empty rows")
	}
}
