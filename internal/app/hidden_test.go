package app

import (
	"context"
	"strings"
	"testing"

	"github.com/lukassto/zaslon/internal/taint"
)

// Hidden characters are built from code points so the repository holds none.
var (
	rlo     = string(rune(0x202E))
	zwsp    = string(rune(0x200B))
	tagChar = string(rune(0xE0041))
)

func TestPostReplacesHiddenText(t *testing.T) {
	r := newRig(t)
	resp := mustJSON(t, map[string]any{"stdout": "a" + rlo + "b " + zwsp + " c" + tagChar, "stderr": ""})
	res := r.ev.Post(context.Background(), input(t, post("Bash", `{"command":"cat notes.txt"}`, resp)))
	if !res.Changed {
		t.Fatalf("result = %+v", res)
	}
	out := mustJSON(t, res.Replacement)
	for _, bad := range []string{rlo, zwsp, tagChar} {
		if strings.Contains(out, bad) {
			t.Errorf("hidden character survived in %s", out)
		}
	}
	if !strings.Contains(out, "[U+202E]") || !strings.Contains(out, "[U+200B]") || !strings.Contains(out, "[U+E0041]") {
		t.Errorf("escapes missing: %s", out)
	}
	if !strings.Contains(res.Warning, "3 hidden") {
		t.Errorf("warning = %q", res.Warning)
	}
	if len(r.taint.marks) != 1 || r.taint.marks[0].Kind != "hidden-text" || r.taint.marks[0].Tier != taint.TierUntrusted {
		t.Errorf("marks = %+v", r.taint.marks)
	}
	e := r.audit.entries[len(r.audit.entries)-1]
	if e.Reason != "hidden-text-output" || strings.Contains(mustJSON(t, e), rlo) {
		t.Errorf("audit = %+v", e)
	}
}

func TestPostHiddenTextInUnsupportedShapeOnlyMarks(t *testing.T) {
	r := newRig(t)
	resp := mustJSON(t, map[string]any{"content": "x" + rlo + "y"})
	res := r.ev.Post(context.Background(), input(t, post("Grep", `{"pattern":"x"}`, resp)))
	if res.Changed || !strings.Contains(res.Warning, "1 hidden") {
		t.Fatalf("result = %+v", res)
	}
	if strings.Contains(res.Warning, "secret-shaped") {
		t.Errorf("hidden text reported as a secret: %q", res.Warning)
	}
	if len(r.taint.marks) != 1 {
		t.Errorf("marks = %+v", r.taint.marks)
	}
}

func TestPostHiddenTextAndSecretCombine(t *testing.T) {
	r := newRig(t)
	resp := mustJSON(t, map[string]any{"stdout": "k=" + secretValue + " " + rlo, "stderr": ""})
	res := r.ev.Post(context.Background(), input(t, post("Bash", `{"command":"env"}`, resp)))
	out := mustJSON(t, res.Replacement)
	if !res.Changed || strings.Contains(out, secretValue) || strings.Contains(out, rlo) || !strings.Contains(out, "[REDACTED:") {
		t.Fatalf("result = %+v %s", res, out)
	}
}

func TestPostHiddenTextMarkFailureWarns(t *testing.T) {
	r := newRig(t)
	r.taint.markErr = errBoom
	resp := mustJSON(t, map[string]any{"stdout": "a" + zwsp, "stderr": ""})
	res := r.ev.Post(context.Background(), input(t, post("Bash", `{"command":"x"}`, resp)))
	if !strings.Contains(res.Warning, "could not record") || len(r.errs) == 0 {
		t.Errorf("warning = %q, errors = %v", res.Warning, r.errs)
	}
}

func TestPreMarksSessionForHiddenInput(t *testing.T) {
	tests := []struct {
		name, input string
		want        bool
	}{
		{"bidi in command", mustJSON(t, map[string]any{"command": "echo " + rlo + "ok"}), true},
		{"zero width nested", mustJSON(t, map[string]any{"edits": []any{map[string]any{"new": "a" + zwsp}}}), true},
		{"plain command", mustJSON(t, map[string]any{"command": "ls -la"}), false},
		{"accented text", mustJSON(t, map[string]any{"command": "echo caf" + string(rune(0xE9))}), false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			r := newRig(t)
			doc := `{"hook_event_name":"PreToolUse","session_id":"s","cwd":"/w","tool_name":"Bash","tool_input":` + tc.input + `}`
			r.ev.PreToolUse(context.Background(), input(t, doc))
			if got := len(r.taint.marks) == 1; got != tc.want {
				t.Fatalf("marked = %v, want %v (%+v)", got, tc.want, r.taint.marks)
			}
			if tc.want && r.taint.marks[0].Kind != "hidden-text" {
				t.Errorf("marks = %+v", r.taint.marks)
			}
		})
	}
}
