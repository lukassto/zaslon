package hook

import (
	"bytes"
	"errors"
	"io"
	"strings"
	"testing"
)

func TestParseInputFixtures(t *testing.T) {
	tests := []struct {
		file  string
		check func(t *testing.T, in Input)
	}{
		{"pre_bash.in.json", func(t *testing.T, in Input) {
			t.Helper()
			if in.HookEventName != "PreToolUse" || in.ToolName != "Bash" || in.ToolUseID != "toolu_01ABC123" {
				t.Errorf("unexpected input %+v", in)
			}
			if in.PermissionMode != "default" || in.Cwd != "/Users/x/project" || in.SessionID != "abc123" {
				t.Errorf("common fields wrong: %+v", in)
			}
			if _, ok := in.Extra["effort"]; !ok {
				t.Error("unknown field effort was not preserved")
			}
			if got := ClaimedReason(in); got != "remove the scratch table, staging only" {
				t.Errorf("ClaimedReason = %q", got)
			}
		}},
		{"post_bash.in.json", func(t *testing.T, in Input) {
			t.Helper()
			if in.DurationMS == nil || *in.DurationMS != 12 {
				t.Errorf("duration_ms = %v", in.DurationMS)
			}
			if !strings.Contains(string(in.ToolResponse), `"stdout":"token=abc"`) {
				t.Errorf("tool_response = %s", in.ToolResponse)
			}
		}},
		{"unknown_fields.in.json", func(t *testing.T, in Input) {
			t.Helper()
			if in.AgentID != "sub1" || in.AgentType != "Explore" {
				t.Errorf("agent fields wrong: %+v", in)
			}
			if string(in.Extra["future_field"]) != `{"a":[1,2,3]}` {
				t.Errorf("future_field = %s", in.Extra["future_field"])
			}
			// Large numbers must survive untouched for updatedInput round trips.
			if got := in.ToolInput["limit"].(interface{ String() string }).String(); got != "10000000000000000001" {
				t.Errorf("limit = %s", got)
			}
		}},
	}
	for _, tt := range tests {
		t.Run(tt.file, func(t *testing.T) {
			in, err := ParseInput(bytes.NewReader(readFixture(t, tt.file)))
			if err != nil {
				t.Fatal(err)
			}
			tt.check(t, in)
		})
	}
}

func TestParseInputErrors(t *testing.T) {
	tests := []struct {
		name, in, want string
	}{
		{"empty", ``, "empty"},
		{"whitespace", "  \n", "empty"},
		{"not json", `PreToolUse`, "not a JSON object"},
		{"array", `[1]`, "not a JSON object"},
		{"null", `null`, "null"},
		{"trailing data", `{"hook_event_name":"PreToolUse"} {}`, "after the JSON object"},
		{"trailing garbage", `{"hook_event_name":"PreToolUse"}x`, "after the JSON object"},
		{"no event", `{"tool_name":"Bash"}`, "no hook_event_name"},
		{"event wrong type", `{"hook_event_name":5}`, "hook_event_name"},
		{"tool_input string", `{"hook_event_name":"PreToolUse","tool_input":"ls"}`, "tool_input"},
		{"tool_name wrong type", `{"hook_event_name":"PreToolUse","tool_name":["Bash"]}`, "tool_name"},
		{"duration wrong type", `{"hook_event_name":"PostToolUse","duration_ms":"x"}`, "duration_ms"},
		{"truncated", `{"hook_event_name":"Pre`, "not a JSON object"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := ParseInput(strings.NewReader(tt.in))
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("err = %v, want containing %q", err, tt.want)
			}
		})
	}
}

func TestParseInputNulls(t *testing.T) {
	in, err := ParseInput(strings.NewReader(`{"hook_event_name":"PreToolUse","tool_name":null,"tool_input":null,"duration_ms":null}`))
	if err != nil {
		t.Fatal(err)
	}
	if in.ToolName != "" || in.ToolInput != nil || in.DurationMS != nil {
		t.Errorf("nulls not zero: %+v", in)
	}
}

func TestParseInputSizeLimit(t *testing.T) {
	prefix := `{"hook_event_name":"PreToolUse","tool_input":{"command":"`
	suffix := `"}}`
	build := func(total int) string {
		return prefix + strings.Repeat("a", total-len(prefix)-len(suffix)) + suffix
	}
	if _, err := ParseInput(strings.NewReader(build(MaxInputBytes))); err != nil {
		t.Errorf("input at the limit must parse: %v", err)
	}
	_, err := ParseInput(strings.NewReader(build(MaxInputBytes + 1)))
	if !errors.Is(err, ErrInputTooLarge) {
		t.Errorf("err = %v, want ErrInputTooLarge", err)
	}
	if _, err := ParseInputBytes(make([]byte, MaxInputBytes+1)); !errors.Is(err, ErrInputTooLarge) {
		t.Errorf("ParseInputBytes err = %v", err)
	}
}

type errReader struct{}

func (errReader) Read([]byte) (int, error) { return 0, io.ErrClosedPipe }

func TestParseInputReadError(t *testing.T) {
	if _, err := ParseInput(errReader{}); err == nil || !errors.Is(err, io.ErrClosedPipe) {
		t.Errorf("err = %v", err)
	}
}

func TestClaimedReason(t *testing.T) {
	tests := []struct {
		name string
		in   Input
		want string
	}{
		{"none", Input{ToolInput: map[string]any{"command": "ls"}}, ""},
		{"not bash", Input{ToolInput: map[string]any{"file_path": "x"}}, ""},
		{"nil input", Input{}, ""},
		{"trailing", Input{ToolInput: map[string]any{"command": "ls # reason: look around"}}, "look around"},
		{"last wins", Input{ToolInput: map[string]any{"command": "a # reason: one\nb # reason: two\nc"}}, "two"},
		{"stops at newline", Input{ToolInput: map[string]any{"command": "a # reason: one\nrm -rf x"}}, "one"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := ClaimedReason(tt.in); got != tt.want {
				t.Errorf("got %q want %q", got, tt.want)
			}
		})
	}
}

func FuzzParseInput(f *testing.F) {
	for _, name := range []string{"pre_bash.in.json", "post_bash.in.json", "post_write.in.json", "unknown_fields.in.json"} {
		f.Add(readFixtureF(f, name))
	}
	f.Add([]byte(`{"hook_event_name":"PreToolUse","tool_input":{"command":"\u202e\u0000"}}`))
	f.Add([]byte(`[]`))
	f.Add([]byte(``))
	f.Fuzz(func(t *testing.T, data []byte) {
		in, err := ParseInputBytes(data)
		if err != nil {
			return
		}
		// Invariants of a successful parse: an event is present, and the
		// parsed fields never make the formatting helpers panic or leak
		// control characters.
		if in.HookEventName == "" {
			t.Fatal("parsed input without an event name")
		}
		msg := FormatReason(Decision{Verdict: VerdictAsk, RuleID: in.ToolName, Reason: in.Cwd, Intent: in.SessionID}, ClaimedReason(in))
		for _, r := range strings.TrimSuffix(msg, "") {
			if r != '\n' && (r < 0x20 || r == 0x7f || (r >= 0x80 && r < 0xA0)) {
				t.Fatalf("control character %U in %q", r, msg)
			}
		}
	})
}

func TestParseInputScratchpad(t *testing.T) {
	in, err := ParseInput(strings.NewReader(`{"hook_event_name":"PreToolUse","session_id":"abc","scratchpad_dir":"/tmp/claude-1000/-p/abc/scratchpad"}`))
	if err != nil {
		t.Fatal(err)
	}
	if in.ScratchpadDir != "/tmp/claude-1000/-p/abc/scratchpad" || in.SessionID != "abc" {
		t.Errorf("session %q scratchpad %q", in.SessionID, in.ScratchpadDir)
	}
	if _, kept := in.Extra["scratchpad_dir"]; kept {
		t.Error("a typed field also landed in Extra")
	}
	if _, err := ParseInput(strings.NewReader(`{"hook_event_name":"PreToolUse","scratchpad_dir":7}`)); err == nil {
		t.Error("a scratchpad of the wrong type must fail closed")
	}
}
