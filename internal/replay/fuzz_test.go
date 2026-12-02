package replay

import (
	"bytes"
	"testing"
)

// FuzzParsers feeds arbitrary lines to every transcript parser and to the
// line splitter. Transcripts are written by agents and tools, so a line can
// be anything: a parser must never panic and must hand out a usable input map
// for every call it reports.
func FuzzParsers(f *testing.F) {
	for _, s := range []string{
		"", "{", "[]", "null", `{"type":"x"}`,
		`{"message":{"content":[{"type":"tool_use","id":"a","name":"Bash","input":{"command":"ls"}}]}}`,
		`{"message":{"content":[{"type":"tool_result","tool_use_id":"a","content":[{"type":"text","text":"x"}]}]}}`,
		`{"type":"response_item","payload":{"type":"function_call","name":"shell","arguments":"{\"command\":[\"ls\"]}","call_id":"c"}}`,
		`{"type":"response_item","payload":{"type":"function_call_output","call_id":"c","output":"{\"output\":\"x\"}"}}`,
		`{"type":"session_meta","payload":{"id":"s","cwd":"/w"}}`,
		"\xff\x00",
	} {
		f.Add([]byte(s))
	}
	cfg := testConfig(f)
	formats := []Format{ClaudeFormat(cfg), CodexFormat(cfg)}
	f.Fuzz(func(t *testing.T, line []byte) {
		for _, fm := range formats {
			p := fm.New()
			for range 2 {
				for _, e := range p.Decode(line) {
					if e.Kind == EventCall && e.Input == nil {
						t.Fatalf("%s: call without input map for %q", fm.Name, line)
					}
				}
			}
		}
		_, _ = scanLines(bytes.NewReader(line), 64, func([]byte) bool { return true })
	})
}
