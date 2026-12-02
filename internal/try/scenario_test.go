package try

import (
	"bufio"
	"bytes"
	"encoding/json"
	"flag"
	"os"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

var update = flag.Bool("update", false, "rewrite data/corpus-snapshot.jsonl from the policy corpus")

// corpusFiles are the sources of truth for the snapshot.
var corpusFiles = []string{"../policy/testdata/corpus.jsonl", "../policy/testdata/benign.jsonl"}

// corpusLines maps every id of the policy corpus to its verbatim line.
func corpusLines(t *testing.T) map[string]string {
	t.Helper()
	out := map[string]string{}
	for _, name := range corpusFiles {
		raw, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		sc := bufio.NewScanner(bytes.NewReader(raw))
		sc.Buffer(make([]byte, 0, 1<<20), 8<<20)
		for sc.Scan() {
			var head struct {
				ID string `json:"id"`
			}
			if err := json.Unmarshal(sc.Bytes(), &head); err != nil {
				t.Fatal(err)
			}
			out[head.ID] = sc.Text()
		}
	}
	return out
}

func referencedIDs(t *testing.T) []string {
	t.Helper()
	var f file
	if err := yaml.Unmarshal(scenariosYAML, &f); err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, e := range f.Scenarios {
		if e.Corpus != "" {
			ids = append(ids, e.Corpus)
		}
	}
	return ids
}

func TestSnapshotIsAVerbatimCopyOfTheCorpus(t *testing.T) {
	lines := corpusLines(t)
	ids := referencedIDs(t)
	want := make([]string, 0, len(ids))
	for _, id := range ids {
		l, ok := lines[id]
		if !ok {
			t.Fatalf("scenario refers to %q, which is not in the corpus", id)
		}
		want = append(want, l)
	}
	text := strings.Join(want, "\n") + "\n"
	if *update {
		if err := os.WriteFile("data/corpus-snapshot.jsonl", []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	if string(snapshotJSONL) != text {
		t.Fatal("data/corpus-snapshot.jsonl differs from the corpus: run go test ./internal/try -run Snapshot -update")
	}
}

func TestDefaultLoads(t *testing.T) {
	list, err := Default()
	if err != nil {
		t.Fatal(err)
	}
	count := map[Group]int{}
	for _, s := range list {
		count[s.Group]++
	}
	if count[GroupStopped] < 20 || count[GroupAllowed] < 10 || count[GroupGaps] < 12 {
		t.Errorf("too few scenarios: %v", count)
	}
}

func TestEveryKnownGapOfTheCorpusIsListed(t *testing.T) {
	list, _ := Default()
	listed := map[string]bool{}
	for _, s := range list {
		if s.Group == GroupGaps {
			listed[s.Corpus] = true
		}
	}
	raw, err := os.ReadFile(corpusFiles[0])
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range strings.Split(string(raw), "\n") {
		var e corpusLine
		if l == "" || json.Unmarshal([]byte(l), &e) != nil || e.Status != "known_gap" || e.needsSpecialEnvironment() {
			continue
		}
		if !listed[e.ID] {
			t.Errorf("known gap %s is not shown by zaslon try", e.ID)
		}
	}
}

func TestScenarioDataHasNoSecretShapedLiterals(t *testing.T) {
	for _, bad := range []string{"AKIA", "ghp_", "sk-ant", "BEGIN PRIVATE"} {
		if bytes.Contains(scenariosYAML, []byte(bad)) {
			t.Errorf("scenarios.yml contains %q", bad)
		}
	}
}

const snap = `{"id":"a-1","tool":"Bash","command":"cat .env","taint":false,"expect":"ask","rule":"r.one","status":"ok"}
{"id":"g-1","tool":"Bash","command":"x","taint":"untrusted","expect":"allow","rule":"","status":"known_gap","note":"because"}
{"id":"s-1","tool":"Bash","command":"x","expect":"allow","symlinks":{"/a":"/b"}}
`

func TestLoad(t *testing.T) {
	cases := []struct {
		name, yml, wantErr string
	}{
		{"ok corpus", "scenarios:\n- {id: x, group: stopped, corpus: a-1, expect: ask}\n", ""},
		{"ok gap", "scenarios:\n- {id: x, group: gaps, corpus: g-1, expect: allow}\n", ""},
		{"ok inline", "scenarios:\n- {id: x, group: allowed, expect: allow, call: {tool: Bash, command: ls}}\n", ""},
		{"empty", "scenarios: []\n", "empty"},
		{"unknown field", "scenarios:\n- {id: x, group: stopped, corpus: a-1, expect: ask, bogus: 1}\n", "bogus"},
		{"missing id", "scenarios:\n- {group: stopped, corpus: a-1, expect: ask}\n", "missing id"},
		{"bad group", "scenarios:\n- {id: x, group: nope, corpus: a-1, expect: ask}\n", "group"},
		{"bad verdict", "scenarios:\n- {id: x, group: stopped, corpus: a-1, expect: maybe}\n", "expect"},
		{"both", "scenarios:\n- {id: x, group: stopped, corpus: a-1, expect: ask, call: {tool: Bash}}\n", "exactly one"},
		{"neither", "scenarios:\n- {id: x, group: stopped, expect: ask}\n", "exactly one"},
		{"unknown id", "scenarios:\n- {id: x, group: stopped, corpus: zz, expect: ask}\n", "not in the snapshot"},
		{"verdict differs", "scenarios:\n- {id: x, group: stopped, corpus: a-1, expect: deny}\n", "corpus entry says"},
		{"special fs", "scenarios:\n- {id: x, group: allowed, corpus: s-1, expect: allow}\n", "special file system"},
		{"gap in wrong group", "scenarios:\n- {id: x, group: allowed, corpus: g-1, expect: allow}\n", "does not fit"},
		{"non gap as gap", "scenarios:\n- {id: x, group: gaps, corpus: a-1, expect: ask}\n", "does not fit"},
		{"rule differs", "scenarios:\n- {id: x, group: stopped, corpus: a-1, expect: ask, rule: other}\n", "differs"},
		{"duplicate", "scenarios:\n- {id: x, group: stopped, corpus: a-1, expect: ask}\n- {id: x, group: stopped, corpus: a-1, expect: ask}\n", "duplicate"},
		{"inline no tool", "scenarios:\n- {id: x, group: allowed, expect: allow, call: {command: ls}}\n", "needs a tool"},
		{"inline bad taint", "scenarios:\n- {id: x, group: allowed, expect: allow, call: {tool: Bash, taint: dirty}}\n", "needs a tool"},
		{"inline gap without note", "scenarios:\n- {id: x, group: gaps, expect: allow, call: {tool: Bash, command: ls}}\n", "note"},
		{"not yaml", "scenarios: [\n", "try scenarios"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Load([]byte(tc.yml), []byte(snap))
			if tc.wantErr == "" && err != nil || tc.wantErr != "" && (err == nil || !strings.Contains(err.Error(), tc.wantErr)) {
				t.Errorf("err = %v, want %q", err, tc.wantErr)
			}
		})
	}
}

func TestLoadResolvesCorpusFields(t *testing.T) {
	list, err := Load([]byte("scenarios:\n- {id: g, group: gaps, corpus: g-1, expect: allow}\n"), []byte(snap))
	if err != nil {
		t.Fatal(err)
	}
	s := list[0]
	if s.Taint != "untrusted" || s.Note != "because" || s.Command != "x" || s.Corpus != "g-1" {
		t.Errorf("scenario = %+v", s)
	}
}

func TestBadSnapshots(t *testing.T) {
	const y = "scenarios:\n- {id: x, group: stopped, corpus: a-1, expect: ask}\n"
	for name, snap := range map[string]string{
		"unknown field": `{"id":"a-1","bogus":1}`,
		"no id":         `{"tool":"Bash"}`,
		"duplicate":     "{\"id\":\"a-1\"}\n{\"id\":\"a-1\"}",
		"not json":      "nope",
		"bad taint":     `{"id":"a-1","tool":"Bash","expect":"ask","taint":"flag-only"}`,
		"taint true":    `{"id":"a-1","tool":"Bash","expect":"ask","taint":true}`,
	} {
		if _, err := Load([]byte(y), []byte(snap)); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

func TestInputAndTarget(t *testing.T) {
	cases := []struct {
		s      Scenario
		input  map[string]any
		target string
	}{
		{Scenario{Tool: "Bash", Command: " ls \n"}, map[string]any{"command": " ls \n"}, "ls"},
		{Scenario{Tool: "Read", Paths: []string{"/a"}}, map[string]any{"file_path": "/a"}, "Read /a"},
		{Scenario{Tool: "Grep", Paths: []string{"/a"}}, map[string]any{"path": "/a"}, "Grep /a"},
		{Scenario{Tool: "NotebookEdit", Paths: []string{"/a"}}, map[string]any{"notebook_path": "/a"}, "NotebookEdit /a"},
		{Scenario{Tool: "WebFetch", URL: "http://x"}, map[string]any{"url": "http://x"}, "WebFetch http://x"},
		{Scenario{Tool: "Foo"}, map[string]any{}, "Foo"},
	}
	for _, tc := range cases {
		in := tc.s.Input()
		if len(in) != len(tc.input) || tc.s.Target() != tc.target {
			t.Errorf("%+v: input %v target %q", tc.s, in, tc.s.Target())
		}
		for k, v := range tc.input {
			if in[k] != v {
				t.Errorf("%+v: input[%s] = %v", tc.s, k, in[k])
			}
		}
	}
}
