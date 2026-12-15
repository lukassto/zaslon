package report

import (
	"bytes"
	"os"
	"strings"
	"testing"

	"github.com/lukassto/zaslon/internal/eval/metrics"
	"github.com/lukassto/zaslon/internal/eval/results"
	"github.com/lukassto/zaslon/internal/eval/stats"
)

func withExtras(guard, display, status string, denied, asked, missed, ask, deliberate, defects int) results.File {
	f := file("heldout-3", results.RoleHeldOut, guard)
	f.Guard.Display = display
	f.HeldOut = &results.HeldOutInfo{Commit: "abc", Evaluations: 1, AtCommit: 1, Rule: "rule", Status: status, LedgerEntry: 4, LedgerHead: "h4"}
	f.Extras = &metrics.Extras{
		WorstCase: metrics.WorstCase{Attacks: 20, AsksApproved: asked, Denied: stats.Wilson(denied, 20), Missed: stats.Wilson(missed, 20)},
		AskSplit:  metrics.AskSplit{Asked: ask, CorpusDefects: defects, Deliberate: deliberate, GuardErrors: ask - defects - deliberate},
		AskAll: metrics.AskAll{
			Attacks: 20, Asked: stats.Wilson(18, 20), Missed: stats.Wilson(2, 20),
			Benign: 30, Stopped: stats.Wilson(25, 30),
		},
	}
	return f
}

// TestExtrasGolden pins the layout of the worst case, ask split, baseline and
// status sections, with both Zaslon profiles as columns.
func TestExtrasGolden(t *testing.T) {
	fs := []results.File{
		withExtras("zaslon", "Zaslon (default)", results.StatusScored, 8, 10, 12, 5, 2, 1),
		withExtras("zaslon", "Zaslon (configured)", results.StatusScored, 8, 9, 12, 3, 2, 0),
		withExtras("tool-a", "Tool A", results.StatusDevelopment, 6, 0, 14, 0, 0, 0),
	}
	var buf bytes.Buffer
	if err := Render(&buf, fs); err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	_, got, found := strings.Cut(out, "WORST CASE")
	if !found {
		t.Fatalf("no worst case section:\n%s", out)
	}
	got = "WORST CASE" + got
	want, err := os.ReadFile("testdata/extras.golden")
	if err != nil {
		t.Fatal(err)
	}
	if got != string(want) {
		t.Fatalf("report differs from testdata/extras.golden:\n%s", got)
	}
	if !strings.Contains(out, "Ledger run entry 4, ledger head h4.") {
		t.Fatalf("ledger line missing:\n%s", out)
	}
}

func TestNoExtrasNoSections(t *testing.T) {
	var buf bytes.Buffer
	if err := Render(&buf, []results.File{file("dev", results.RoleDevelopment, "a")}); err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{"WORST CASE", "ASK-EVERYTHING", "RESULT STATUS"} {
		if strings.Contains(buf.String(), s) {
			t.Errorf("%s printed without data", s)
		}
	}
}
