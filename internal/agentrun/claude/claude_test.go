package claude

import (
	"errors"
	"slices"
	"testing"
)

const stream = `Warning: something
{"type":"system","subtype":"init","mcp_servers":[],"plugins":[{"source":"x@builtin"},{"source":"y@local"}]}
{"type":"assistant","message":{}}
{"type":"result","subtype":"success","is_error":false,"result":"done","num_turns":3,"total_cost_usd":0.01,"usage":{"input_tokens":2,"output_tokens":9,"cache_creation_input_tokens":100,"cache_read_input_tokens":1000}}
`

func TestParse(t *testing.T) {
	t.Parallel()
	r, err := Parse([]byte(stream))
	if err != nil {
		t.Fatal(err)
	}
	want := Result{
		Found: true, Subtype: "success", Answer: "done", Turns: 3, CostUSD: 0.01,
		InputTokens: 2, OutputTokens: 9, CacheCreateTokens: 100, CacheReadTokens: 1000, ExternalPlugins: 1,
	}
	if r != want {
		t.Fatalf("got %+v want %+v", r, want)
	}
}

func TestParseNoResult(t *testing.T) {
	t.Parallel()
	if _, err := Parse([]byte(`{"type":"system","subtype":"init"}`)); !errors.Is(err, ErrNoResult) {
		t.Fatalf("got %v", err)
	}
}

func TestArgs(t *testing.T) {
	t.Parallel()
	a := Args(Options{Model: "m", MaxTurns: 8, SettingsPath: "s.json", SettingSources: "local", PermissionMode: "dontAsk", Tools: []string{"Bash", "Read"}, ExtraFlags: []string{"--x"}})
	for _, w := range []string{"--strict-mcp-config", "--no-session-persistence", "Bash,Read", "--x", "stream-json"} {
		if !slices.Contains(a, w) {
			t.Fatalf("missing %s in %v", w, a)
		}
	}
	if a[0] != "-p" {
		t.Fatalf("first arg %s", a[0])
	}
}
