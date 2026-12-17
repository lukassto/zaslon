package view

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/lukassto/zaslon/internal/audit"
)

const layout = time.RFC3339Nano

func sample() []audit.Entry {
	return []audit.Entry{
		{Time: "2026-12-01T10:00:00Z", Event: "pre", Tool: "Bash", Verdict: "allow", Rule: "r.a", Session: "s1", Hash: "h1"},
		{Time: "2026-12-01T11:00:00Z", Event: "pre", Tool: "Bash", Verdict: "ask", Rule: "r.b", Session: "s1", Hash: "h2"},
		{Time: "2026-12-02T09:00:00Z", Event: "pre", Tool: "Read", Verdict: "deny", Rule: "r.b", Session: "s2", Monitored: true, Hash: "h3"},
		{Time: "2026-12-02T10:00:00Z", Event: "rotate", Hash: "h4"},
		{Time: "2026-12-02T11:00:00Z", Event: "pre", Tool: "Bash", Verdict: "ask", Rule: "r.b", Session: "s2", Hash: "h5"},
	}
}

func TestSelect(t *testing.T) {
	since := time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC)
	tests := []struct {
		name  string
		f     Filter
		limit int
		want  []string
	}{
		{"all", Filter{}, 0, []string{"h1", "h2", "h3", "h4", "h5"}},
		{"rule", Filter{Rule: "r.b"}, 0, []string{"h2", "h3", "h5"}},
		{"verdict", Filter{Verdict: "ask"}, 0, []string{"h2", "h5"}},
		{"tool", Filter{Tool: "Read"}, 0, []string{"h3"}},
		{"session", Filter{Session: "s2"}, 0, []string{"h3", "h5"}},
		{"monitored", Filter{Monitored: true}, 0, []string{"h3"}},
		{"since", Filter{Since: since}, 0, []string{"h3", "h4", "h5"}},
		{"until", Filter{Until: since}, 0, []string{"h1", "h2"}},
		{"until is exclusive", Filter{Until: time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)}, 0, []string{"h1", "h2", "h3"}},
		{"range", Filter{Since: since, Until: time.Date(2026, 12, 2, 10, 30, 0, 0, time.UTC)}, 0, []string{"h3", "h4"}},
		{"combined", Filter{Rule: "r.b", Since: since, Verdict: "ask"}, 0, []string{"h5"}},
		{"limit keeps the newest", Filter{}, 2, []string{"h4", "h5"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got []string
			for _, e := range Select(sample(), tt.f, layout, tt.limit) {
				got = append(got, e.Hash)
			}
			if strings.Join(got, ",") != strings.Join(tt.want, ",") {
				t.Errorf("got %v, want %v", got, tt.want)
			}
		})
	}
}

func TestSummarize(t *testing.T) {
	s := Summarize(sample(), layout, "2006-01-02")
	if s.Entries != 4 { // the rotate record has no verdict
		t.Errorf("entries %d", s.Entries)
	}
	if s.Rules[0].Name != "r.b" || s.Rules[0].N != 3 {
		t.Errorf("rules %+v", s.Rules)
	}
	if len(s.Days) != 2 || s.Days[0].Label != "2026-12-01" || s.Days[0].Rate() != 0.5 || s.Days[1].Ask != 1 {
		t.Errorf("days %+v", s.Days)
	}
	if (Day{}).Rate() != 0 {
		t.Error("empty day rate")
	}
}

func TestExportFormats(t *testing.T) {
	cfg, err := DefaultConfig()
	if err != nil {
		t.Fatal(err)
	}
	var js bytes.Buffer
	if err := Export(&js, FormatJSON, sample(), cfg, layout); err != nil {
		t.Fatal(err)
	}
	var back []audit.Entry
	if err := json.Unmarshal(js.Bytes(), &back); err != nil || len(back) != 5 {
		t.Errorf("json: %v %d", err, len(back))
	}
	var cs bytes.Buffer
	if err := Export(&cs, FormatCSV, sample(), cfg, layout); err != nil {
		t.Fatal(err)
	}
	rows, err := csv.NewReader(&cs).ReadAll()
	if err != nil || len(rows) != 6 || rows[0][0] != "time" || rows[3][6] != "true" {
		t.Errorf("csv: %v %v", err, rows)
	}
	var otlp bytes.Buffer
	if err := Export(&otlp, FormatOTLP, sample(), cfg, layout); err != nil {
		t.Fatal(err)
	}
	var doc struct {
		ResourceLogs []struct {
			ScopeLogs []struct {
				LogRecords []struct {
					SeverityNumber int    `json:"severityNumber"`
					TimeUnixNano   string `json:"timeUnixNano"`
				} `json:"logRecords"`
			} `json:"scopeLogs"`
		} `json:"resourceLogs"`
	}
	if err := json.Unmarshal(otlp.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	recs := doc.ResourceLogs[0].ScopeLogs[0].LogRecords
	if len(recs) != 5 || recs[2].SeverityNumber != 17 || recs[1].SeverityNumber != 13 || recs[0].TimeUnixNano == "0" {
		t.Errorf("otlp records %+v", recs)
	}
	if err := Export(&js, "xml", nil, cfg, layout); err == nil {
		t.Error("unknown format accepted")
	}
	var empty bytes.Buffer
	_ = Export(&empty, FormatJSON, nil, cfg, layout)
	if strings.TrimSpace(empty.String()) != "[]" {
		t.Errorf("empty json %q", empty.String())
	}
}

func TestExportNeverCarriesContent(t *testing.T) {
	cfg, _ := DefaultConfig()
	e := []audit.Entry{{Time: "2026-12-01T10:00:00Z", Event: "pre", Verdict: "deny", Rule: "r", InputSHA256: "abc", Hash: "h"}}
	for _, f := range []string{FormatJSON, FormatCSV, FormatOTLP} {
		var b bytes.Buffer
		_ = Export(&b, f, e, cfg, layout)
		if strings.Contains(b.String(), "preview") {
			t.Errorf("%s exports a preview field", f)
		}
	}
}
