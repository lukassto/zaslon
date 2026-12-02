package replay

import (
	"os"
	"reflect"
	"strings"
	"testing"
)

func decodeFile(t *testing.T, f Format, path string) []Event {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	p := f.New()
	out := make([]Event, 0, 16)
	for _, l := range strings.Split(string(raw), "\n") {
		out = append(out, p.Decode([]byte(l))...)
	}
	return out
}

func TestClaudeParserFixture(t *testing.T) {
	evs := decodeFile(t, ClaudeFormat(testConfig(t)), "testdata/claude/session.jsonl")
	var calls, results int
	for _, e := range evs {
		if e.Kind == EventCall {
			calls++
			if e.Session != "s1" || e.Cwd != "/Users/dev/proj" || e.At.IsZero() {
				t.Errorf("incomplete event %+v", e)
			}
		} else {
			results++
		}
	}
	if calls != 5 || results != 2 {
		t.Fatalf("calls %d results %d", calls, results)
	}
	if evs[0].Tool != "Bash" || evs[0].Input["command"] != "ls -la /Users/dev/proj/src" {
		t.Errorf("first call %+v", evs[0])
	}
	if evs[len(evs)-1].Output != "Some page text\n" {
		t.Errorf("list result flattened to %q", evs[len(evs)-1].Output)
	}
}

func TestClaudeParserTolerance(t *testing.T) {
	p := claudeParser{}
	for _, line := range []string{
		``, `{`, `[]`, `{"message":{"content":"tool_use"}}`,
		`{"message":{"content":[{"type":"tool_use","id":"x","name":"Bash","input":"notanobject"}]},"future":{"a":1}}`,
	} {
		for _, e := range p.Decode([]byte(line)) {
			if e.Input == nil {
				t.Errorf("line %q gave a call without input map", line)
			}
		}
	}
}

func TestCodexParserFixture(t *testing.T) {
	evs := decodeFile(t, CodexFormat(testConfig(t)), "testdata/codex/rollout-2026-11-30T10-00-00-cx1.jsonl")
	type brief struct {
		Kind            EventKind
		Tool, Cmd, File string
	}
	got := make([]brief, 0, len(evs))
	for _, e := range evs {
		b := brief{Kind: e.Kind, Tool: e.Tool}
		b.Cmd, _ = e.Input["command"].(string)
		b.File, _ = e.Input["file_path"].(string)
		if e.Session != "cx1" {
			t.Errorf("session %q", e.Session)
		}
		got = append(got, b)
	}
	want := []brief{
		{EventCall, "Bash", "ls", ""},
		{EventResult, "", "", ""},
		{EventCall, "Bash", "cat ~/.aws/credentials", ""},
		{EventCall, "Edit", "", "notes.txt"},
		{EventCall, "Bash", "git status", ""},
		{EventCall, "mcp__docs__search", "", ""},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v\nwant %+v", got, want)
	}
	if evs[0].Cwd != "/Users/dev/proj" || evs[1].Output != "a.txt" {
		t.Errorf("cwd or output: %+v %+v", evs[0], evs[1])
	}
}

func TestCodexLegacyLayoutAndTolerance(t *testing.T) {
	p := CodexFormat(testConfig(t)).New()
	evs := p.Decode([]byte(`{"type":"function_call","name":"shell","arguments":"{\"command\":[\"echo\",\"a b\"]}","call_id":"k"}`))
	if len(evs) != 1 || evs[0].Input["command"] != "echo 'a b'" {
		t.Fatalf("legacy layout: %+v", evs)
	}
	for _, l := range []string{``, `nope`, `{"type":"response_item","payload":5}`, `{"type":"response_item","payload":{"type":"future_item"}}`} {
		if got := p.Decode([]byte(l)); len(got) != 0 {
			t.Errorf("line %q gave %+v", l, got)
		}
	}
}

func TestShellJoin(t *testing.T) {
	c := testConfig(t).Codex
	tests := []struct {
		argv []string
		want string
	}{
		{[]string{"bash", "-lc", "ls | wc -l"}, "ls | wc -l"},
		{[]string{"/bin/zsh", "-c", "echo hi"}, "echo hi"},
		{[]string{"git", "commit", "-m", "it's"}, `git commit -m 'it'\''s'`},
		{[]string{"ls", "-la"}, "ls -la"},
		{nil, ""},
	}
	for _, tt := range tests {
		if got := shellJoin(tt.argv, c); got != tt.want {
			t.Errorf("shellJoin(%v) = %q, want %q", tt.argv, got, tt.want)
		}
	}
}

func TestPatchWithoutFileStaysOneCall(t *testing.T) {
	p := &codexParser{cfg: testConfig(t).Codex}
	evs := p.patch("id", "/w", "garbage", testNow)
	if len(evs) != 1 || evs[0].Tool != "apply_patch" {
		t.Fatalf("got %+v", evs)
	}
}

// TestCodexParserRealShapes reads a rollout shaped like the ones the Codex
// CLI writes (codex-rs protocol ResponseItem and RolloutItem): context lines,
// messages and reasoning that are no calls, a JSON string of arguments, an
// output that is a list of content items, an MCP name with and without a
// namespace, an exec action and a web search without call id.
func TestCodexParserRealShapes(t *testing.T) {
	evs := decodeFile(t, CodexFormat(testConfig(t)), "testdata/codex/rollout-2026-12-02T09-00-00-real.jsonl")
	type want struct {
		kind    EventKind
		tool    string
		command string
		output  string
	}
	wants := []want{
		{EventCall, "Bash", "ls -la", ""},
		{EventResult, "", "", "total 0\n"},
		{EventCall, "mcp__docs__search", "", ""},
		{EventResult, "", "", "result text\n"},
		{EventCall, "mcp__codex_apps__gmail__get_recent_emails", "", ""},
		{EventCall, "Bash", "git status", ""},
		{EventCall, "WebSearch", "", ""},
	}
	if len(evs) != len(wants) {
		t.Fatalf("got %d events, want %d: %+v", len(evs), len(wants), evs)
	}
	for i, w := range wants {
		e := evs[i]
		cmd, _ := e.Input["command"].(string)
		if e.Kind != w.kind || e.Tool != w.tool || cmd != w.command || e.Output != w.output || e.Session != "0198a1b2-c3d4-7e5f-8a9b-0c1d2e3f4a5b" {
			t.Errorf("event %d = %+v, want %+v", i, e, w)
		}
	}
	if evs[0].Cwd != "/Users/dev/proj" {
		t.Errorf("cwd %q", evs[0].Cwd)
	}
}
