package update

import (
	"reflect"
	"strings"
	"testing"
)

const sampleNotes = `## [0.4.0](https://github.com/x/y/compare/v0.3.1...v0.4.0) (2026-12-20)

### Features

* **popup:** add a sound ([#12](https://github.com/x/y/issues/12)) ([abc1234](https://github.com/x/y/commit/abc1234def))
* plain entry (#13)
* **docs:** **bold** and ` + "`code`" + ` see https://example.com/x

### Bug Fixes

* **cli:** fix the thing ([deadbeef](https://github.com/x/y/commit/deadbeef))

### Documentation

* not counted
`

func TestSummarizeNotes(t *testing.T) {
	cfg, err := DefaultConfig()
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name  string
		notes string
		want  Summary
	}{
		{"sections, links, hashes, scopes", sampleNotes, Summary{
			New:   []string{"Popup: add a sound", "plain entry", "Docs: bold and code see"},
			Fixed: []string{"CLI: fix the thing"},
		}},
		{"acronym scopes are capitals", "### Features\n* **cli:** a\n* **Ui:** b\n* **mcp:** c\n* **ci:** d\n* **api:** e\n* **clipboard:** f\n", Summary{
			New: []string{"CLI: a", "UI: b", "MCP: c", "CI: d", "API: e", "Clipboard: f"},
		}},
		{"dash bullets", "### Features\n- one\n- two\n", Summary{New: []string{"one", "two"}}},
		{"only fixes", "### Bug Fixes\n* a\n", Summary{Fixed: []string{"a"}}},
		{"entry that is only a reference", "### Features\n* ([#1](u))\n", Summary{}},
		{"free text", "Fixes things.\nSecond line.", Summary{}},
		{"empty", "", Summary{}},
		{"bullets outside a known section", "* orphan\n### Other\n* x", Summary{}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := SummarizeNotes(tc.notes, cfg.Notes)
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("got %#v, want %#v", got, tc.want)
			}
			if got.Empty() != (len(tc.want.New)+len(tc.want.Fixed) == 0) {
				t.Error("Empty disagrees")
			}
		})
	}
}

func TestSummaryNeverHoldsLinksOrHashes(t *testing.T) {
	cfg, _ := DefaultConfig()
	s := SummarizeNotes(sampleNotes, cfg.Notes)
	for _, e := range append(s.New, s.Fixed...) {
		if strings.ContainsAny(e, "[]()*`#") || strings.Contains(e, "http") || strings.Contains(e, "abc1234") {
			t.Errorf("entry not plain: %q", e)
		}
	}
}

func TestEllipsize(t *testing.T) {
	tests := []struct {
		in    string
		width int
		want  string
	}{
		{"short", 10, "short"},
		{"exactly10!", 10, "exactly10!"},
		{"this is longer than ten", 10, "this is l…"},
		{"ünïcödé text here", 8, "ünïcödé…"},
		{"anything", 0, "anything"},
		{"abc", 1, "abc"[:0] + "…"},
	}
	for _, tc := range tests {
		if got := ellipsize(tc.in, tc.width, "…"); got != tc.want {
			t.Errorf("ellipsize(%q, %d) = %q, want %q", tc.in, tc.width, got, tc.want)
		}
	}
}
