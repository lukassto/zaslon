package cli

import (
	"encoding/json"
	"errors"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/lukassto/zaslon/internal/audit"
	"github.com/lukassto/zaslon/internal/policy"
	"github.com/lukassto/zaslon/internal/taint"
)

const preBash = `{"hook_event_name":"PreToolUse","session_id":"s1","cwd":"/work","tool_name":"Bash","tool_input":{"command":"%s"}}`

func pre(cmd string) string {
	return strings.Replace(preBash, "%s", cmd, 1)
}

func decoded(t *testing.T, s string) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal([]byte(s), &m); err != nil {
		t.Fatalf("stdout is not JSON: %q (%v)", s, err)
	}
	return m
}

func permission(t *testing.T, s string) (decision, reason string) {
	t.Helper()
	hs, _ := decoded(t, s)["hookSpecificOutput"].(map[string]any)
	decision, _ = hs["permissionDecision"].(string)
	reason, _ = hs["permissionDecisionReason"].(string)
	return decision, reason
}

func TestHookPre(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		verdict  policy.Verdict
		wantDec  string
		wantText string
	}{
		{"allow is silent", pre("ls"), policy.Allow, "", ""},
		{"ask", pre("rm -rf x"), policy.Ask, "ask", "zaslon: ask [r.id]"},
		{"deny", pre("rm -rf x"), policy.Deny, "deny", "zaslon: denied [r.id]"},
		{"garbage fails closed", "not json", policy.Allow, "ask", "hook.failure.input"},
		{"empty fails closed", "", policy.Allow, "ask", "hook.failure.input"},
		{"wrong event fails closed", `{"hook_event_name":"PostToolUse"}`, policy.Allow, "ask", "hook.failure.input"},
		{"invalid verdict fails closed", pre("ls"), policy.Verdict("maybe"), "ask", "hook.failure.evaluator"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newHarness(t)
			h.judge.decide = func(policy.Call, taint.State) policy.Decision {
				return policy.Decision{Verdict: tt.verdict, RuleID: "r.id", Reason: "because", Alternative: "use ls"}
			}
			h.stdin(tt.input)
			if code := h.run("hook", "pre"); code != 0 {
				t.Fatalf("exit = %d, stderr %s", code, h.errb)
			}
			if tt.wantDec == "" {
				if h.out.Len() != 0 {
					t.Errorf("stdout = %q, want empty", h.out)
				}
				return
			}
			dec, reason := permission(t, h.out.String())
			if dec != tt.wantDec || !strings.Contains(reason, tt.wantText) {
				t.Errorf("decision %q reason %q, want %q containing %q", dec, reason, tt.wantDec, tt.wantText)
			}
		})
	}
}

func TestHookPreMapsTheCallAndRecordsAudit(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the harness fakes a POSIX host (slash paths, mode bits, GOOS linux)")
	}
	h := newHarness(t)
	h.vars["CLAUDE_PROJECT_DIR"] = "/work"
	h.stdin(pre("ls # reason: tidy up"))
	if code := h.run("hook", "pre"); code != 0 {
		t.Fatal(code)
	}
	if len(h.judge.calls) != 1 {
		t.Fatalf("judge calls = %d", len(h.judge.calls))
	}
	c := h.judge.calls[0]
	if c.Tool != "Bash" || c.Session != "s1" || c.ProjectDir != "/work" || c.Home != h.env.Platform.Home || c.ClaimedReason != "tidy up" {
		t.Errorf("call = %+v", c)
	}
	rep, err := audit.Verify(filepath.Join(h.root, "state", "audit.jsonl"))
	if err != nil || !rep.OK || rep.Entries != 1 {
		t.Fatalf("audit: %+v %v", rep, err)
	}
	raw := readFile(t, filepath.Join(h.root, "state", "audit.jsonl"))
	if strings.Contains(raw, "tidy up") || strings.Contains(raw, `"ls`) {
		t.Errorf("the audit log holds input text: %s", raw)
	}
}

func TestHookPreReadsTaintState(t *testing.T) {
	h := newHarness(t)
	h.stdin(`{"hook_event_name":"PostToolUse","session_id":"s1","tool_name":"WebFetch","tool_input":{"url":"https://x.example"},"tool_response":{"result":"hi"}}`)
	if code := h.run("hook", "post"); code != 0 {
		t.Fatal(code)
	}
	h.stdin(pre("ls"))
	h.run("hook", "pre")
	st := h.judge.states[len(h.judge.states)-1]
	if !st.Tainted || st.Tier != taint.TierUntrusted {
		t.Errorf("state after a web fetch = %+v", st)
	}
}

func TestHookAuditDisabled(t *testing.T) {
	h := newHarness(t)
	h.vars["ZASLON_AUDIT_ENABLED"] = "false"
	h.stdin(pre("ls"))
	h.run("hook", "pre")
	if fileExists(filepath.Join(h.root, "state", "audit.jsonl")) {
		t.Error("an audit log was written although audit.enabled is false")
	}
}

func TestHookPost(t *testing.T) {
	secret := "AKIA" + "QWERTYUIOP" + "ASDFGH"
	bash := func(out string) string {
		b, _ := json.Marshal(map[string]any{
			"hook_event_name": "PostToolUse", "session_id": "s1", "tool_name": "Bash",
			"tool_input":    map[string]any{"command": "env"},
			"tool_response": map[string]any{"stdout": out, "stderr": "", "interrupted": false, "isImage": false},
		})
		return string(b)
	}
	tests := []struct {
		name       string
		input      string
		wantEmpty  bool
		wantAll    []string
		wantAbsent []string
	}{
		{"clean output is silent", bash("hello"), true, nil, nil},
		{
			"secret is replaced in the host shape", bash("key=" + secret), false,
			[]string{`"updatedToolOutput"`, `"interrupted":false`, "[REDACTED:"},
			[]string{secret},
		},
		{
			"unknown tool shape gets a warning", `{"hook_event_name":"PostToolUse","session_id":"s","tool_name":"Read","tool_input":{"file_path":"/p/f"},"tool_response":{"file":{"content":"` + secret + `"}}}`, false,
			[]string{`"additionalContext"`, "could not remove it", "systemMessage"},
			[]string{secret},
		},
		{"garbage keeps the result and warns", "{", false, []string{"hook.failure.input", "was not checked"}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newHarness(t)
			h.stdin(tt.input)
			if code := h.run("hook", "post"); code != 0 {
				t.Fatalf("exit %d", code)
			}
			if tt.wantEmpty != (h.out.Len() == 0) {
				t.Fatalf("stdout = %q", h.out)
			}
			h.mustContain("stdout", h.out.String(), tt.wantAll...)
			h.mustNotContain("stdout", h.out.String(), tt.wantAbsent...)
			h.mustNotContain("stderr", h.errb.String(), secret)
		})
	}
}

func TestHookConfigProblemsFailClosed(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the harness fakes a POSIX host (slash paths, mode bits, GOOS linux)")
	}
	h := newHarness(t)
	h.setConfig("bogus: 1\n")
	h.stdin(pre("ls"))
	if code := h.run("hook", "pre"); code != 0 {
		t.Fatalf("exit %d", code)
	}
	dec, reason := permission(t, h.out.String())
	if dec != "ask" || !strings.Contains(reason, "zaslon.config") {
		t.Errorf("decision %q reason %q", dec, reason)
	}
	h.mustContain("stderr", h.errb.String(), `config key "bogus"`)
	if len(h.judge.calls) != 0 {
		t.Error("the judge ran with a broken config")
	}
}

func TestHookWithoutEngineFailsClosed(t *testing.T) {
	h := newHarness(t)
	h.env.Engine = nil
	h.stdin(pre("ls"))
	h.run("hook", "pre")
	dec, reason := permission(t, h.out.String())
	if dec != "ask" || !strings.Contains(reason, "zaslon.setup") {
		t.Errorf("decision %q reason %q", dec, reason)
	}
}

func TestHookEngineErrorFailsClosed(t *testing.T) {
	h := newHarness(t)
	h.env.Engine = func(EngineInput) (judgeT, error) { return nil, errBoom }
	h.stdin(pre("ls"))
	h.run("hook", "pre")
	dec, _ := permission(t, h.out.String())
	if dec != "ask" {
		t.Errorf("decision %q", dec)
	}
	h.mustContain("stderr", h.errb.String(), "boom")
}

func TestHookInputCap(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the harness fakes a POSIX host (slash paths, mode bits, GOOS linux)")
	}
	h := newHarness(t)
	h.vars["ZASLON_HOOK_MAX_INPUT_BYTES"] = "1024"
	h.stdin(pre(strings.Repeat("a", 4000)))
	h.run("hook", "pre")
	dec, reason := permission(t, h.out.String())
	if dec != "ask" || !strings.Contains(reason, "hook.failure.input") {
		t.Errorf("decision %q reason %q", dec, reason)
	}
	if len(h.judge.calls) != 0 {
		t.Error("oversized input reached the judge")
	}
}

func TestHookTimeoutFlag(t *testing.T) {
	h := newHarness(t)
	h.judge.decide = func(policy.Call, taint.State) policy.Decision {
		select {} // never answers
	}
	h.stdin(pre("ls"))
	if code := h.run("hook", "pre", "--timeout", "100ms"); code != 0 {
		t.Fatal(code)
	}
	dec, reason := permission(t, h.out.String())
	if dec != "ask" || !strings.Contains(reason, "hook.failure.timeout") {
		t.Errorf("decision %q reason %q", dec, reason)
	}
}

func TestHookUsage(t *testing.T) {
	h := newHarness(t)
	for _, args := range [][]string{{"hook"}, {"hook", "--timeout", "1s"}, {"hook", "pre", "--bad"}} {
		if code := h.run(args...); code != 2 {
			t.Errorf("%v: exit %d", args, code)
		}
	}
	h.stdin(pre("ls"))
	if code := h.run("hook", "sideways"); code != 0 {
		t.Errorf("unknown event exit %d", code)
	}
	dec, reason := permission(t, h.out.String())
	if dec != "ask" || !strings.Contains(reason, "unknown-event") {
		t.Errorf("decision %q reason %q", dec, reason)
	}
}

func TestHookNotifies(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the harness fakes a POSIX host (slash paths, mode bits, GOOS linux)")
	}
	h := newHarness(t)
	h.vars["ZASLON_NOTIFY_BELL"] = "true"
	h.vars["ZASLON_NOTIFY_COMMAND"] = "/usr/local/bin/beep"
	h.judge.decide = func(policy.Call, taint.State) policy.Decision {
		return policy.Decision{Verdict: policy.Ask, RuleID: "r.id"}
	}
	h.stdin(pre("x"))
	h.run("hook", "pre")
	if !strings.Contains(h.errb.String(), "\a") {
		t.Error("no bell")
	}
	if len(h.runner.calls) != 1 || h.runner.calls[0] != "/usr/local/bin/beep ask r.id" {
		t.Errorf("notify command calls = %v", h.runner.calls)
	}
	// An allow does not notify.
	h.runner.calls = nil
	h.judge.decide = nil
	h.stdin(pre("ls"))
	h.run("hook", "pre")
	if len(h.runner.calls) != 0 {
		t.Errorf("allow notified: %v", h.runner.calls)
	}
}

func TestHookWithUnusableStateDir(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the harness fakes a POSIX host (slash paths, mode bits, GOOS linux)")
	}
	h := newHarness(t)
	// A state directory below a regular file cannot be created.
	blocker := filepath.Join(h.root, "blocker")
	writeReal(t, blocker, "x")
	h.vars["ZASLON_STATE_DIR"] = filepath.Join(blocker, "state")
	h.stdin(pre("ls"))
	if code := h.run("hook", "pre"); code != 0 {
		t.Fatal(code)
	}
	st := h.judge.states[0]
	if !st.Tainted || st.Tier != taint.TierUntrusted {
		t.Errorf("state = %+v, want the pessimistic state", st)
	}
	h.mustContain("stderr", h.errb.String(), "warning")
}

func TestCappedReader(t *testing.T) {
	tests := []struct {
		name    string
		in      string
		limit   int64
		wantErr bool
	}{
		{"under", "abc", 10, false},
		{"exact", "abcde", 5, false},
		{"over by one", "abcdef", 5, true},
		{"way over", strings.Repeat("a", 1000), 5, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := &cappedReader{r: strings.NewReader(tt.in), left: tt.limit}
			var got []byte
			buf := make([]byte, 4)
			var err error
			for err == nil {
				var n int
				n, err = r.Read(buf)
				got = append(got, buf[:n]...)
			}
			if errors.Is(err, errInputTooLarge) != tt.wantErr {
				t.Errorf("err = %v", err)
			}
			if int64(len(got)) > tt.limit {
				t.Errorf("read %d bytes past the limit %d", len(got), tt.limit)
			}
		})
	}
}
