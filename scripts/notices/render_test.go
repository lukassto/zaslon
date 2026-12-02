package main

import (
	"strings"
	"testing"
)

func sampleDocument() document {
	mit := licenceText{file: "LICENSE", ids: []string{"MIT"}, text: "MIT text"}
	return document{
		header: "# Title\n",
		modules: []component{
			{name: "b/mod", version: "v1", spdx: "MIT", copyright: "Copyright 2020 A | B", source: "https://x", usedBy: []string{"internal/x"}, texts: []licenceText{mit}},
			{name: "a/mod", version: "v2", spdx: "MIT", copyright: "c", source: "https://y", texts: []licenceText{mit, {file: "NOTICE", text: "note ``` fence"}}},
		},
		sources: []dataSource{
			{name: "d", taken: "t", adapted: true, spdx: "MIT", licenceFile: "p/LICENSE", regenerate: "make d", locations: []location{{path: "f1", note: "n."}, {path: "f2"}}},
			{name: "e", taken: "t", spdx: "MIT", licenceFile: "p/LICENSE", locations: []location{{path: "f3"}}},
		},
		data: []component{
			{name: "d", version: "ref", spdx: "MIT", usedBy: []string{"f1", "f2"}, texts: []licenceText{mit}},
			{name: "e", version: "ref", spdx: "MIT", usedBy: []string{"f3"}, texts: []licenceText{mit}},
		},
	}
}

func TestRenderIsDeterministicAndDeduplicates(t *testing.T) {
	d := sampleDocument()
	a, b := render(d), render(d)
	if a != b {
		t.Fatal("render is not deterministic")
	}
	if strings.Count(a, "MIT text") != 1 {
		t.Fatalf("licence text is not deduplicated:\n%s", a)
	}
	for _, want := range []string{
		"Used by: a/mod, b/mod, d, e.",
		"Copyright 2020 A \\| B",
		"````text\nnote ``` fence\n````",
		"- Adapted: yes, changed or converted",
		"- Adapted: no, verbatim copy",
		"  - `f1`: n.\n",
		"  - `f2`\n",
		"- Regenerate with `make d`.",
		"### 2. NOTICE",
	} {
		if !strings.Contains(a, want) {
			t.Errorf("output lacks %q", want)
		}
	}
	if strings.Count(a, "Regenerate") != 1 {
		t.Error("regenerate line should only appear for entries that have one")
	}
	if strings.Contains(a, "\n\n\n") || !strings.HasSuffix(a, "\n") {
		t.Error("unexpected blank lines")
	}
}
