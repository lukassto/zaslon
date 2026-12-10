package hook

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"testing"
	"time"
)

func askEval() *fakeEvaluator {
	return &fakeEvaluator{pre: func(context.Context, Input) Decision {
		return Decision{Verdict: "ask", RuleID: "db.sql.drop-table", Reason: "Destructive SQL", Intent: "psql: DROP TABLE tmp_import"}
	}}
}

// TestRunGolden runs every event and verdict against fixtures and compares
// stdout with the golden JSON.
func TestRunGolden(t *testing.T) {
	tests := []struct {
		name   string
		event  string
		input  string
		eval   *fakeEvaluator
		opts   Options
		golden string
	}{
		{"pre ask", "pre", "pre_bash.in.json", askEval(), Options{}, "pre_ask.golden.json"},
		{"pre ask without a reason", "pre", "pre_bash_noreason.in.json", askEval(), Options{}, "pre_ask_noreason.golden.json"},
		{"pre ask of a subagent without a reason", "pre", "pre_bash_subagent.in.json", askEval(), Options{}, "pre_ask_subagent.golden.json"},
		{"pre deny with alternative", "pre", "pre_bash.in.json", &fakeEvaluator{pre: func(context.Context, Input) Decision {
			return Decision{Verdict: "deny", RuleID: "db.sql.drop-table", Reason: "DROP TABLE on a non-scratch database is blocked by policy.", Alternative: "run the statement against the local scratch database."}
		}}, Options{}, "pre_deny_alternative.golden.json"},
		{"pre deny without alternative", "PreToolUse", "pre_bash.in.json", &fakeEvaluator{pre: func(context.Context, Input) Decision {
			return Decision{Verdict: "deny", RuleID: "secrets.read.cloud-credentials", Reason: "Reading ~/.aws/credentials is not allowed."}
		}}, Options{}, "pre_deny_none.golden.json"},
		{"pre allow is silent by default", "pre", "pre_bash.in.json", &fakeEvaluator{pre: func(context.Context, Input) Decision {
			return Decision{Verdict: "allow"}
		}}, Options{}, "pre_allow_silent.golden.json"},
		{"pre allow emitted", "pre", "pre_bash.in.json", &fakeEvaluator{pre: func(context.Context, Input) Decision {
			return Decision{Verdict: "allow"}
		}}, Options{EmitAllow: true}, "pre_allow_emitted.golden.json"},
		{"pre rewrite asks with the new input", "pre", "pre_bash.in.json", &fakeEvaluator{pre: func(context.Context, Input) Decision {
			return Decision{Verdict: "ask", RuleID: "git.reset-hard", Reason: "stash first", UpdatedInput: &UpdatedInput{Fields: map[string]any{"command": "git stash push -u"}}, Notice: "Zaslon rewrote the command."}
		}}, Options{}, "pre_rewrite_ask.golden.json"},
		{"pre rewrite of an allow leaves the decision to the host", "pre", "pre_bash.in.json", &fakeEvaluator{pre: func(context.Context, Input) Decision {
			return Decision{Verdict: "", UpdatedInput: &UpdatedInput{Fields: map[string]any{"command": "git push --force-with-lease"}}, Notice: "Zaslon rewrote the command."}
		}}, Options{}, "pre_rewrite_allow.golden.json"},
		{"pre rewrite that runs", "pre", "pre_bash.in.json", &fakeEvaluator{pre: func(context.Context, Input) Decision {
			return Decision{Verdict: "allow", UpdatedInput: &UpdatedInput{Fields: map[string]any{"command": "git stash push -u"}}}
		}}, Options{}, "pre_rewrite_run.golden.json"},
		{"post replacement", "post", "post_bash.in.json", &fakeEvaluator{post: func(context.Context, Input) (any, bool) {
			return map[string]any{"stdout": "token=[REDACTED:generic]", "stderr": "", "interrupted": false, "isImage": false}, true
		}}, Options{}, "post_replace.golden.json"},
		{"post unchanged", "post", "post_write.in.json", &fakeEvaluator{post: func(context.Context, Input) (any, bool) {
			return nil, false
		}}, Options{}, "post_unchanged.golden.json"},
		{"post empty string replacement", "PostToolUse", "post_bash.in.json", &fakeEvaluator{post: func(context.Context, Input) (any, bool) {
			return "", true
		}}, Options{}, "post_replace_empty.golden.json"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var out, errOut bytes.Buffer
			code := RunWith(t.Context(), tt.eval, tt.event, bytes.NewReader(readFixture(t, tt.input)), &out, &errOut, tt.opts)
			if code != 0 {
				t.Errorf("exit code = %d", code)
			}
			if errOut.Len() != 0 {
				t.Errorf("stderr = %q", errOut.String())
			}
			checkGolden(t, tt.golden, out.Bytes())
			if out.Len() > 0 && !json.Valid(out.Bytes()) {
				t.Errorf("stdout is not valid JSON: %s", out.String())
			}
		})
	}
}

// TestRunPassesInputToEvaluator checks the evaluator sees the parsed input
// and the context carries a deadline.
func TestRunPassesInputToEvaluator(t *testing.T) {
	ev := &fakeEvaluator{pre: func(ctx context.Context, in Input) Decision {
		if _, ok := ctx.Deadline(); !ok {
			t.Error("context has no deadline")
		}
		return Decision{Verdict: "allow"}
	}}
	var out bytes.Buffer
	RunEnv(t.Context(), ev, "pre", Streams{In: bytes.NewReader(readFixture(t, "pre_bash.in.json")), Out: &out, Err: io.Discard}, func(string) string { return "" })
	if ev.preCalls != 1 || ev.lastPreSeen.ToolName != "Bash" {
		t.Errorf("evaluator calls = %d, input = %+v", ev.preCalls, ev.lastPreSeen)
	}
}

// TestRunFailuresFailClosed injects every kind of failure and requires ask
// (PreToolUse) or a warning that keeps the tool result (PostToolUse).
func TestRunFailuresFailClosed(t *testing.T) {
	pre := readFixture(t, "pre_bash.in.json")
	post := readFixture(t, "post_bash.in.json")
	panicker := &fakeEvaluator{
		pre:  func(context.Context, Input) Decision { panic("secret-looking text sk-abc") },
		post: func(context.Context, Input) (any, bool) { panic(errors.New("boom")) },
	}
	invalid := &fakeEvaluator{
		pre: func(context.Context, Input) Decision { return Decision{Verdict: "permit"} },
	}
	empty := &fakeEvaluator{
		pre: func(context.Context, Input) Decision { return Decision{} },
	}
	slow := &fakeEvaluator{
		pre:  func(ctx context.Context, _ Input) Decision { <-ctx.Done(); return Decision{Verdict: "allow"} },
		post: func(ctx context.Context, _ Input) (any, bool) { <-ctx.Done(); return nil, false },
	}
	unencodable := &fakeEvaluator{
		post: func(context.Context, Input) (any, bool) { return make(chan int), true },
	}
	ok := askEval()

	tests := []struct {
		name     string
		eval     Evaluator
		event    string
		stdin    io.Reader
		wantRule string
		wantPost bool
	}{
		{"pre: panic", panicker, "pre", bytes.NewReader(pre), "hook.failure.panic", false},
		{"pre: invalid verdict", invalid, "pre", bytes.NewReader(pre), "hook.failure.evaluator", false},
		{"pre: empty verdict", empty, "pre", bytes.NewReader(pre), "hook.failure.evaluator", false},
		{"pre: timeout", slow, "pre", bytes.NewReader(pre), "hook.failure.timeout", false},
		{"pre: garbage input", ok, "pre", strings.NewReader("not json"), "hook.failure.input", false},
		{"pre: empty input", ok, "pre", strings.NewReader(""), "hook.failure.input", false},
		{"pre: oversized input", ok, "pre", io.MultiReader(strings.NewReader(`{"hook_event_name":"PreToolUse","x":"`), &zeroReader{n: MaxInputBytes}), "hook.failure.input", false},
		{"pre: read error", ok, "pre", errReader{}, "hook.failure.input", false},
		{"pre: event mismatch", ok, "pre", bytes.NewReader(post), "hook.failure.input", false},
		{"unknown event word", ok, "sideways", bytes.NewReader(pre), "hook.failure.unknown-event", false},
		{"empty event", ok, "", bytes.NewReader(pre), "hook.failure.unknown-event", false},
		{"post: panic", panicker, "post", bytes.NewReader(post), "hook.failure.panic", true},
		{"post: timeout", slow, "post", bytes.NewReader(post), "hook.failure.timeout", true},
		{"post: garbage input", ok, "post", strings.NewReader("{"), "hook.failure.input", true},
		{"post: event mismatch", ok, "post", bytes.NewReader(pre), "hook.failure.input", true},
		{"post: unencodable replacement", unencodable, "post", bytes.NewReader(post), "hook.failure.encode", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var out, errOut bytes.Buffer
			start := time.Now()
			// Only the timeout rows need a short deadline. A short one on the oversized
			// input made the read itself time out on slow CI machines with the race detector.
			timeout := 5 * time.Second
			if strings.Contains(tt.name, "timeout") {
				timeout = 100 * time.Millisecond
			}
			code := RunWith(t.Context(), tt.eval, tt.event, tt.stdin, &out, &errOut, Options{Timeout: timeout})
			if time.Since(start) > 3*time.Second {
				t.Error("failure path took too long")
			}
			if code != 0 {
				t.Errorf("exit code = %d, want 0 (exit 2 would block without asking, others fail open)", code)
			}
			var resp Response
			if err := json.Unmarshal(out.Bytes(), &resp); err != nil {
				t.Fatalf("stdout %q is not a JSON response: %v", out.String(), err)
			}
			h := resp.HookSpecificOutput
			if h == nil {
				t.Fatalf("no hookSpecificOutput in %s", out.String())
			}
			if strings.Contains(out.String()+errOut.String(), "sk-abc") {
				t.Error("panic value leaked into the output")
			}
			if tt.wantPost {
				if h.HookEventName != EventPostToolUse || h.UpdatedToolOutput != nil || h.PermissionDecision != "" {
					t.Errorf("post failure must only add context: %s", out.String())
				}
				if !strings.Contains(h.AdditionalContext, "["+tt.wantRule+"]") || resp.SystemMessage == "" {
					t.Errorf("warning does not name the failure: %s", out.String())
				}
				return
			}
			if h.HookEventName != EventPreToolUse || h.PermissionDecision != VerdictAsk {
				t.Errorf("want ask, got %s", out.String())
			}
			if !strings.Contains(h.PermissionDecisionReason, "["+tt.wantRule+"]") {
				t.Errorf("reason does not name %s: %q", tt.wantRule, h.PermissionDecisionReason)
			}
		})
	}
}

// zeroReader yields n bytes of 'a' and then a closing quote and brace.
type zeroReader struct{ n int }

func (z *zeroReader) Read(p []byte) (int, error) {
	if z.n <= 0 {
		return 0, io.EOF
	}
	n := min(len(p), z.n)
	for i := range n {
		p[i] = 'a'
	}
	z.n -= n
	return n, nil
}

// TestRunFailureGolden pins the exact JSON of two failure answers.
func TestRunFailureGolden(t *testing.T) {
	var out bytes.Buffer
	RunWith(t.Context(), askEval(), "pre", strings.NewReader("{"), &out, io.Discard, Options{})
	checkGolden(t, "fail_pre_input.golden.json", out.Bytes())

	out.Reset()
	RunWith(t.Context(), askEval(), "post", strings.NewReader("{"), &out, io.Discard, Options{})
	checkGolden(t, "fail_post_input.golden.json", out.Bytes())
}

// TestRunHangingStdin proves a stdin that never delivers cannot hold the hook.
func TestRunHangingStdin(t *testing.T) {
	pr, pw := io.Pipe()
	defer pw.Close()
	var out bytes.Buffer
	start := time.Now()
	code := RunWith(t.Context(), askEval(), "pre", pr, &out, io.Discard, Options{Timeout: 50 * time.Millisecond})
	if code != 0 || !strings.Contains(out.String(), "hook.failure.timeout") {
		t.Errorf("code=%d out=%s", code, out.String())
	}
	if time.Since(start) > 2*time.Second {
		t.Error("took too long")
	}
}

type failWriter struct{}

func (failWriter) Write([]byte) (int, error) { return 0, io.ErrClosedPipe }

func TestRunStdoutWriteFailure(t *testing.T) {
	var errOut bytes.Buffer
	code := RunWith(t.Context(), askEval(), "pre", bytes.NewReader(readFixture(t, "pre_bash.in.json")), failWriter{}, &errOut, Options{})
	if code == 0 || !strings.Contains(errOut.String(), "cannot write") {
		t.Errorf("code=%d stderr=%q", code, errOut.String())
	}
}

func TestRunDefaultTimeout(t *testing.T) {
	getenv := func(k string) string {
		if k == EnvTimeout {
			return "bogus"
		}
		return ""
	}
	var out, errOut bytes.Buffer
	code := RunEnv(t.Context(), askEval(), "pre", Streams{In: bytes.NewReader(readFixture(t, "pre_bash.in.json")), Out: &out, Err: &errOut}, getenv)
	if code != 0 || !strings.Contains(errOut.String(), "warning") || !strings.Contains(out.String(), `"permissionDecision":"ask"`) {
		t.Errorf("code=%d stderr=%q stdout=%q", code, errOut.String(), out.String())
	}
}

func TestTimeoutFromEnv(t *testing.T) {
	tests := []struct {
		val     string
		want    time.Duration
		wantErr bool
	}{
		{"", DefaultTimeout, false},
		{"500ms", 500 * time.Millisecond, false},
		{"3s", 3 * time.Second, false},
		{"3", 3 * time.Second, false},
		{" 4 ", 4 * time.Second, false},
		{"0", DefaultTimeout, true},
		{"-1s", DefaultTimeout, true},
		{"1h", DefaultTimeout, true},
		{"soon", DefaultTimeout, true},
	}
	for _, tt := range tests {
		t.Run(tt.val, func(t *testing.T) {
			got, err := TimeoutFromEnv(func(string) string { return tt.val })
			if got != tt.want || (err != nil) != tt.wantErr {
				t.Errorf("got %v, %v", got, err)
			}
		})
	}
}

// TestFailureReasonsAreSanitised makes sure text from the agent that ends up
// in a failure reason cannot carry control or invisible characters.
func TestFailureReasonsAreSanitised(t *testing.T) {
	in := `{"hook_event_name":"Pre\u202eTool\nUse"}`
	var out bytes.Buffer
	RunWith(t.Context(), askEval(), "pre", strings.NewReader(in), &out, io.Discard, Options{})
	var resp Response
	if err := json.Unmarshal(out.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	reason := resp.HookSpecificOutput.PermissionDecisionReason
	if strings.ContainsAny(reason, "\u202e") || strings.Count(reason, "\n") != 0 {
		t.Errorf("reason not sanitised: %q", reason)
	}
}

type promptSpy struct {
	*fakeEvaluator
	got string
}

func (p *promptSpy) UserPrompt(_ context.Context, prompt string, _ Input) { p.got = prompt }

func TestPromptEventReachesAnObserverAndAnswersNothing(t *testing.T) {
	spy := &promptSpy{fakeEvaluator: askEval()}
	var out, errb bytes.Buffer
	doc := `{"hook_event_name":"UserPromptSubmit","session_id":"s","prompt":"use https://x.example"}`
	code := Execute(context.Background(), spy, "prompt", Streams{In: strings.NewReader(doc), Out: &out, Err: &errb}, Options{})
	if code != ExitOK || out.Len() != 0 || spy.got != "use https://x.example" {
		t.Errorf("code %d, out %q, prompt %q", code, out.String(), spy.got)
	}
	// An evaluator without the interface ignores the event.
	out.Reset()
	if code := Execute(context.Background(), askEval(), "prompt", Streams{In: strings.NewReader(doc), Out: &out, Err: &errb}, Options{}); code != ExitOK || out.Len() != 0 {
		t.Errorf("code %d, out %q", code, out.String())
	}
	// A broken input answers nothing for this event, never an ask.
	out.Reset()
	Execute(context.Background(), spy, "prompt", Streams{In: strings.NewReader("{"), Out: &out, Err: &errb}, Options{})
	if out.Len() != 0 {
		t.Errorf("out %q", out.String())
	}
}

func TestPreToolUseRewriteRejectsDeny(t *testing.T) {
	if _, err := PreToolUseRewrite("deny", "", "", map[string]any{"command": "x"}); err == nil {
		t.Fatal("a rewrite with a deny verdict must be an error")
	}
}
