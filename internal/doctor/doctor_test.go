package doctor

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

var update = flag.Bool("update", false, "rewrite golden files")

func sampleReport() Report {
	return Report{Entries: []Entry{
		{ID: "a.ok", Title: "All good", Result: Result{Status: OK, Detail: "fine."}},
		{ID: "b.warn", Title: "Meh", Result: Result{Status: Warn, Detail: "not great.", Fix: "Do a thing."}},
		{ID: "c.fail", Title: "Broken", Result: Result{Status: Fail, Detail: "bad <path> & more.", Fix: "Fix it."}},
	}}
}

func golden(t *testing.T, name string, got []byte) {
	t.Helper()
	p := filepath.Join("testdata", name)
	if *update {
		if err := os.WriteFile(p, got, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(want, got) {
		t.Errorf("golden %s differs\nwant:\n%s\ngot:\n%s", name, want, got)
	}
}

func TestRenderGolden(t *testing.T) {
	var plain, colour, js bytes.Buffer
	if err := RenderText(&plain, sampleReport(), false); err != nil {
		t.Fatal(err)
	}
	if err := RenderText(&colour, sampleReport(), true); err != nil {
		t.Fatal(err)
	}
	if err := RenderJSON(&js, sampleReport()); err != nil {
		t.Fatal(err)
	}
	golden(t, "report.plain.golden.txt", plain.Bytes())
	golden(t, "report.color.golden.txt", colour.Bytes())
	golden(t, "report.golden.json", js.Bytes())
	if strings.Contains(plain.String(), "\x1b") {
		t.Error("plain output contains escape sequences")
	}
	if !json.Valid(js.Bytes()) {
		t.Error("invalid JSON")
	}
}

func TestRenderEmptyJSON(t *testing.T) {
	var b bytes.Buffer
	if err := RenderJSON(&b, Report{}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(b.String(), `"results": []`) {
		t.Errorf("empty results must be [] not null: %s", b.String())
	}
}

func TestRenderCleansHostileText(t *testing.T) {
	r := Report{Entries: []Entry{{ID: "x", Title: "T\x1b[2J", Result: Result{Status: Warn, Detail: "a\n[ ok ] forged\u202e line", Fix: "f\r\nx"}}}}
	var b bytes.Buffer
	if err := RenderText(&b, r, false); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(b.String(), "\x1b") || strings.Contains(b.String(), "\u202e") || strings.Count(b.String(), "[ ok ]") != 0 && strings.Contains(b.String(), "\n[ ok ]") {
		t.Errorf("not cleaned: %q", b.String())
	}
	if n := strings.Count(b.String(), "\n"); n != 4 {
		t.Errorf("lines = %d, want 4 (entry, fix, blank, summary): %q", n, b.String())
	}
}

func TestExitCode(t *testing.T) {
	tests := []struct {
		name string
		st   []Status
		want int
	}{
		{"empty", nil, 0},
		{"all ok", []Status{OK, OK}, 0},
		{"warning", []Status{OK, Warn}, 1},
		{"failure", []Status{OK, Fail}, 2},
		{"both", []Status{Warn, Fail, Warn}, 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var r Report
			for _, s := range tt.st {
				r.Entries = append(r.Entries, Entry{Result: Result{Status: s}})
			}
			if got := r.ExitCode(); got != tt.want {
				t.Errorf("got %d want %d", got, tt.want)
			}
		})
	}
}

func TestRunContainsBrokenChecks(t *testing.T) {
	rep := Run(t.Context(), []Check{
		{ID: "panic", Run: func(context.Context) Result { panic("boom") }},
		{ID: "nil"},
		{ID: "weird", Run: func(context.Context) Result { return Result{Status: "great"} }},
		{ID: "ok", Run: func(context.Context) Result { return Result{Status: OK} }},
	})
	want := []Status{Fail, Fail, Fail, OK}
	for i, e := range rep.Entries {
		if e.Status != want[i] {
			t.Errorf("%s = %s", e.ID, e.Status)
		}
	}
	if rep.ExitCode() != ExitFailures {
		t.Error("exit code must be 2")
	}
}

func TestSummaryCompactOmitsZeroParts(t *testing.T) {
	mk := func(ok, warn, fail int) Report {
		var r Report
		for range ok {
			r.Entries = append(r.Entries, Entry{Result: Result{Status: OK}})
		}
		for range warn {
			r.Entries = append(r.Entries, Entry{Result: Result{Status: Warn}})
		}
		for range fail {
			r.Entries = append(r.Entries, Entry{Result: Result{Status: Fail}})
		}
		return r
	}
	for want, r := range map[string]Report{
		"24 ok": mk(24, 0, 0), "23 ok, 1 warning": mk(23, 1, 0), "22 ok, 1 warning, 1 failure": mk(22, 1, 1),
		"20 ok, 2 warnings, 2 failures": mk(20, 2, 2), "0 ok, 1 failure": mk(0, 0, 1),
	} {
		if got := SummaryCompact(r); got != want {
			t.Errorf("SummaryCompact = %q, want %q", got, want)
		}
	}
}
