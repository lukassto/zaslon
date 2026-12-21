package cli

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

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
	t.Parallel()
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
			t.Parallel()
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
	t.Parallel()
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
	t.Parallel()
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
	t.Parallel()
	h := newHarness(t)
	h.vars["ZASLON_AUDIT_ENABLED"] = "false"
	h.stdin(pre("ls"))
	h.run("hook", "pre")
	if fileExists(filepath.Join(h.root, "state", "audit.jsonl")) {
		t.Error("an audit log was written although audit.enabled is false")
	}
}

func TestHookPost(t *testing.T) {
	t.Parallel()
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
			t.Parallel()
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
	t.Parallel()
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

func TestHookPostRedactsWithAnInvalidConfig(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" {
		t.Skip("the harness fakes a POSIX host (slash paths, mode bits, GOOS linux)")
	}
	h := newHarness(t)
	h.env.HookStateDir = func() (string, error) { return filepath.Join(h.root, "state"), nil }
	h.setConfig("bogus: 1\n")
	h.stdin(postWithSecret("s-bad", ""))
	if code := h.run("hook", "post"); code != 0 {
		t.Fatalf("exit %d", code)
	}
	h.mustContain("stdout", h.out.String(), `"updatedToolOutput"`, "[REDACTED:")
	h.mustNotContain("stdout", h.out.String(), notifyKey)
	h.mustContain("stderr", h.errb.String(), `config key "bogus"`)
	h.mustNotContain("stderr", h.errb.String(), notifyKey)
	rep, err := audit.Verify(h.auditPath())
	if err != nil || !rep.OK || rep.Entries == 0 {
		t.Fatalf("audit: %+v %v stderr %s", rep, err, h.errb.String())
	}
	if raw := readFile(t, h.auditPath()); strings.Contains(raw, notifyKey) {
		t.Errorf("the audit log holds the secret: %s", raw)
	}

	// A pre event with the same broken config still asks.
	h.out.Reset()
	h.stdin(pre("ls"))
	h.run("hook", "pre")
	dec, reason := permission(t, h.out.String())
	if dec != "ask" || !strings.Contains(reason, "zaslon.config") {
		t.Errorf("pre: decision %q reason %q", dec, reason)
	}
	if len(h.judge.calls) != 0 {
		t.Error("the judge ran with a broken config")
	}

	// A valid config redacts as before and prints no config error.
	ok := newHarness(t)
	ok.stdin(postWithSecret("s-ok", ""))
	ok.run("hook", "post")
	ok.mustContain("stdout", ok.out.String(), "[REDACTED:")
	ok.mustNotContain("stderr", ok.errb.String(), "config key")
}

func TestHookWithoutEngineFailsClosed(t *testing.T) {
	t.Parallel()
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
	t.Parallel()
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
	t.Parallel()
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
	t.Parallel()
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
	t.Parallel()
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
	t.Parallel()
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
	t.Parallel()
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
	t.Parallel()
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

// fakeDetach records what the notify command would be started with.
type fakeDetach struct {
	names []string
	docs  []string
	times []time.Duration
	err   error
}

func (f *fakeDetach) Start(_ context.Context, name string, stdin []byte, timeout time.Duration) error {
	f.names, f.docs, f.times = append(f.names, name), append(f.docs, string(stdin)), append(f.times, timeout)
	return f.err
}

// A secret-shaped value is assembled at run time so the repository never holds
// a literal one.
var notifyKey = "AKIA" + "QWERTYUIOP" + "ASDFGH"

func postWithSecret(session, extra string) string {
	return `{"hook_event_name":"PostToolUse","session_id":"` + session + `"` + extra + `,"tool_name":"Bash","tool_input":{"command":"env"},` +
		`"tool_response":{"stdout":"k=` + notifyKey + `","stderr":"","interrupted":false,"isImage":false}}`
}

func TestHookNotifiesOfARedactionInTheBackground(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" {
		t.Skip("the harness fakes a POSIX host (slash paths, mode bits, GOOS linux)")
	}
	h := newHarness(t)
	d := &fakeDetach{}
	h.env.Detach = d
	h.vars["ZASLON_NOTIFY_COMMAND"] = "/usr/local/bin/tell"
	h.vars["ZASLON_NOTIFY_ON"] = "redaction"
	h.vars["ZASLON_NOTIFY_BELL"] = "true"
	h.stdin(postWithSecret("sess-9", `,"agent_id":"a1","agent_type":"researcher"`))
	if code := h.run("hook", "post"); code != 0 {
		t.Fatal(code)
	}
	if len(d.names) != 1 || d.names[0] != "/usr/local/bin/tell" || d.times[0] != time.Second {
		t.Fatalf("started %v with timeouts %v", d.names, d.times)
	}
	var got map[string]any
	if err := json.Unmarshal([]byte(d.docs[0]), &got); err != nil {
		t.Fatalf("payload %q: %v", d.docs[0], err)
	}
	labels, _ := got["labels"].([]any)
	if got["event"] != "redaction" || got["tool"] != "Bash" || got["session_id"] != "sess-9" || got["agent_type"] != "researcher" || got["subagent"] != true || len(labels) == 0 || len(got) != 6 {
		t.Errorf("payload = %v", got)
	}
	if strings.Contains(d.docs[0], notifyKey) {
		t.Errorf("the payload holds the secret: %s", d.docs[0])
	}
	// Nothing went through the synchronous runner, which would pass arguments,
	// and the bell is for decisions.
	if len(h.runner.calls) != 0 || strings.Contains(h.errb.String(), "\a") {
		t.Errorf("runner calls %v, bell %q", h.runner.calls, h.errb.String())
	}
	// The same label in the same session is announced once.
	h.stdin(postWithSecret("sess-9", ""))
	h.run("hook", "post")
	if len(d.names) != 1 {
		t.Errorf("a repeat started the command again: %d", len(d.names))
	}
	// Another session announces it again, a main session names no agent.
	h.stdin(postWithSecret("sess-10", ""))
	h.run("hook", "post")
	if len(d.names) != 2 || !strings.Contains(d.docs[1], `"subagent":false`) || !strings.Contains(d.docs[1], `"agent_type":""`) {
		t.Errorf("second session: %v %v", d.names, d.docs)
	}
}

func TestHookNotifyOnSelectsTheEvents(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" {
		t.Skip("the harness fakes a POSIX host (slash paths, mode bits, GOOS linux)")
	}
	tests := []struct {
		name, on     string
		wantDetached int
		wantRun      []string
		wantBell     bool
	}{
		{"default notifies a decision and no redaction", "", 0, []string{"/usr/local/bin/tell ask r.id"}, true},
		{"redaction only", "redaction", 1, nil, false},
		{"everything", "ask,deny,redaction", 1, []string{"/usr/local/bin/tell ask r.id"}, true},
		{"deny only does not notify an ask", "deny", 0, nil, false},
		{"nothing", "[]", 0, nil, false},
	}
	for _, tc := range tests {
		h := newHarness(t)
		d := &fakeDetach{}
		h.env.Detach = d
		h.vars["ZASLON_NOTIFY_COMMAND"] = "/usr/local/bin/tell"
		h.vars["ZASLON_NOTIFY_BELL"] = "true"
		if tc.on == "[]" {
			h.vars["ZASLON_NOTIFY_ON"] = ","
		} else if tc.on != "" {
			h.vars["ZASLON_NOTIFY_ON"] = tc.on
		}
		h.judge.decide = func(policy.Call, taint.State) policy.Decision {
			return policy.Decision{Verdict: policy.Ask, RuleID: "r.id"}
		}
		h.stdin(pre("x"))
		h.run("hook", "pre")
		belled := strings.Contains(h.errb.String(), "\a")
		h.stdin(postWithSecret("s", ""))
		h.run("hook", "post")
		if len(d.names) != tc.wantDetached || !slices.Equal(h.runner.calls, tc.wantRun) || belled != tc.wantBell {
			t.Errorf("%s: detached %d, runner %v, bell %v", tc.name, len(d.names), h.runner.calls, belled)
		}
	}
}

func TestHookRedactionWithoutACommandOrDetacherDoesNothing(t *testing.T) {
	t.Parallel()
	// An absolute path on every platform: a relative command is a config error.
	tell := filepath.Join(t.TempDir(), "tell")
	h := newHarness(t)
	d := &fakeDetach{}
	h.env.Detach = d
	h.vars["ZASLON_NOTIFY_BELL"] = "true"
	h.vars["ZASLON_NOTIFY_ON"] = "redaction"
	h.stdin(postWithSecret("s", ""))
	if code := h.run("hook", "post"); code != 0 || len(d.names) != 0 {
		t.Errorf("exit %d, started %v", code, d.names)
	}
	h = newHarness(t)
	h.vars["ZASLON_NOTIFY_COMMAND"] = tell
	h.vars["ZASLON_NOTIFY_ON"] = "redaction"
	h.stdin(postWithSecret("s", ""))
	if code := h.run("hook", "post"); code != 0 {
		t.Errorf("no detacher: exit %d", code)
	}
	// A command that cannot be started changes nothing about the answer.
	h = newHarness(t)
	h.env.Detach = &fakeDetach{err: errors.New("no such file")}
	h.vars["ZASLON_NOTIFY_COMMAND"] = tell
	h.vars["ZASLON_NOTIFY_ON"] = "redaction"
	h.stdin(postWithSecret("s", ""))
	h.run("hook", "post")
	if !strings.Contains(h.out.String(), "REDACTED") {
		t.Errorf("the replacement is missing: %s", h.out.String())
	}
}

// A rule of the base parity set (a Vault service token) redacts like any other
// and announces itself only when notify.on lists redaction: the default stays
// ask and deny.
func TestHookRedactionOfABaseParityRuleFollowsNotifyOn(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" {
		t.Skip("the harness fakes a POSIX host (slash paths, mode bits, GOOS linux)")
	}
	token := "hvs." + "CAESIJ7x9QkLm2Pw4Rt8Yb3Nv6Zd1Hf5Gs0AeKjUiOp"
	post := `{"hook_event_name":"PostToolUse","session_id":"s","tool_name":"Bash","tool_input":{"command":"vault login"},` +
		`"tool_response":{"stdout":"token ` + token + `","stderr":"","interrupted":false,"isImage":false}}`
	for _, on := range []string{"", "redaction"} {
		h := newHarness(t)
		d := &fakeDetach{}
		h.env.Detach = d
		h.vars["ZASLON_NOTIFY_COMMAND"] = "/usr/local/bin/tell"
		if on != "" {
			h.vars["ZASLON_NOTIFY_ON"] = on
		}
		h.stdin(post)
		if code := h.run("hook", "post"); code != 0 {
			t.Fatalf("on=%q: exit %d", on, code)
		}
		if strings.Contains(h.out.String(), token) || !strings.Contains(h.out.String(), "REDACTED") {
			t.Errorf("on=%q: the token is not redacted: %s", on, h.out.String())
		}
		want := 0
		if on == "redaction" {
			want = 1
		}
		if len(d.names) != want || strings.Contains(strings.Join(d.docs, ""), token) {
			t.Errorf("on=%q: started %d commands, docs %v", on, len(d.names), d.docs)
		}
	}
}
