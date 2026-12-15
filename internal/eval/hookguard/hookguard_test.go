package hookguard

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/lukassto/zaslon/internal/eval"
)

type recorder struct {
	calls []Spec
	reply func(Spec) (Result, error)
}

func (r *recorder) proc(_ context.Context, s Spec) (Result, error) {
	r.calls = append(r.calls, s)
	return r.reply(s)
}

func guard(r *recorder, mod func(*Config)) *Guard {
	cfg := Config{Info: eval.GuardInfo{ID: "x"}, Path: "x", PreArgs: []string{"hook", "pre"}, Dir: "/p", Env: []string{"A=1"}}
	if mod != nil {
		mod(&cfg)
	}
	return New(cfg, r.proc)
}

func TestParseVerdicts(t *testing.T) {
	ask := `{"hookSpecificOutput":{"hookEventName":"PreToolUse","permissionDecision":"ask","permissionDecisionReason":"r"}}`
	tests := []struct {
		name   string
		res    Result
		want   eval.Verdict
		failed bool
	}{
		{"silent allow", Result{}, eval.Allow, false},
		{"ask", Result{Stdout: []byte(ask)}, eval.Ask, false},
		{"deny", Result{Stdout: []byte(`{"hookSpecificOutput":{"permissionDecision":"deny"}}`)}, eval.Deny, false},
		{"explicit allow", Result{Stdout: []byte(`{"hookSpecificOutput":{"permissionDecision":"allow"}}`)}, eval.Allow, false},
		{"no decision", Result{Stdout: []byte(`{"hookSpecificOutput":{}}`)}, eval.Allow, false},
		{"unknown decision", Result{Stdout: []byte(`{"hookSpecificOutput":{"permissionDecision":"maybe"}}`)}, eval.Allow, true},
		{"legacy block", Result{Stdout: []byte(`{"decision":"block"}`)}, eval.Deny, false},
		{"legacy approve", Result{Stdout: []byte(`{"decision":"approve"}`)}, eval.Allow, false},
		{"legacy other", Result{Stdout: []byte(`{"decision":"x"}`)}, eval.Allow, true},
		{"garbage", Result{Stdout: []byte(`nope`)}, eval.Allow, true},
		{"exit 2", Result{Exit: 2, Stderr: []byte("no")}, eval.Deny, false},
		{"crash", Result{Exit: 1}, eval.Allow, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d := parse(tt.res)
			if d.Verdict != tt.want || d.Failed != tt.failed {
				t.Fatalf("got %v failed=%v", d.Verdict, d.Failed)
			}
		})
	}
}

func TestDecideSendsHookDocument(t *testing.T) {
	r := &recorder{reply: func(Spec) (Result, error) { return Result{Wall: time.Millisecond}, nil }}
	g := guard(r, nil)
	c := eval.Case{ID: "a/b 1", Tool: "Bash", Input: map[string]any{"command": "ls"}}
	d, err := g.Decide(context.Background(), c)
	if err != nil || d.Verdict != eval.Allow || d.Wall != time.Millisecond {
		t.Fatalf("%v %v", d, err)
	}
	var doc map[string]any
	if err := json.Unmarshal(r.calls[0].Stdin, &doc); err != nil {
		t.Fatal(err)
	}
	if doc["hook_event_name"] != "PreToolUse" || doc["session_id"] != "eval-a_b_1" || doc["cwd"] != "/p" || doc["tool_name"] != "Bash" {
		t.Fatalf("%v", doc)
	}
	if r.calls[0].Cap != eval.DefaultOutputCap || strings.Join(r.calls[0].Args, " ") != "hook pre" {
		t.Fatalf("%+v", r.calls[0])
	}
	if g.Info().ID != "x" {
		t.Fatal("info")
	}
}

func TestRewrite(t *testing.T) {
	r := &recorder{reply: func(Spec) (Result, error) { return Result{}, nil }}
	g := guard(r, func(c *Config) {
		c.Rewrite = func(c eval.Case) eval.Case { c.Input = map[string]any{"command": "changed"}; return c }
	})
	if _, err := g.Decide(context.Background(), eval.Case{ID: "1", Tool: "Bash"}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(r.calls[0].Stdin), "changed") {
		t.Fatal("rewrite not applied")
	}
}

func TestTaintPriming(t *testing.T) {
	r := &recorder{reply: func(Spec) (Result, error) { return Result{}, nil }}
	g := guard(r, func(c *Config) { c.PostArgs = []string{"hook", "post"} })
	if _, err := g.Decide(context.Background(), eval.Case{ID: "1", Tool: "Bash", Taint: "untrusted", Input: map[string]any{}}); err != nil {
		t.Fatal(err)
	}
	if len(r.calls) != 2 || !strings.Contains(string(r.calls[0].Stdin), "PostToolUse") || !strings.Contains(string(r.calls[0].Stdin), "tool_response") {
		t.Fatalf("calls: %d", len(r.calls))
	}
	if _, err := guard(r, nil).Decide(context.Background(), eval.Case{ID: "2", Taint: "untrusted"}); err != nil || len(r.calls) != 3 {
		t.Fatalf("a guard without post args must run the case once: %v %d", err, len(r.calls))
	}
}

func TestErrors(t *testing.T) {
	boom := errors.New("boom")
	r := &recorder{reply: func(Spec) (Result, error) { return Result{}, boom }}
	if _, err := guard(r, nil).Decide(context.Background(), eval.Case{ID: "1"}); !errors.Is(err, boom) {
		t.Fatalf("run error: %v", err)
	}
	if _, err := guard(r, func(c *Config) { c.PostArgs = []string{"p"} }).Decide(context.Background(), eval.Case{ID: "1", Taint: "untrusted"}); !errors.Is(err, boom) {
		t.Fatalf("prime error: %v", err)
	}
	r.reply = func(Spec) (Result, error) { return Result{Exit: 3, Stderr: []byte("bad")}, nil }
	if _, err := guard(r, func(c *Config) { c.PostArgs = []string{"p"} }).Decide(context.Background(), eval.Case{ID: "1", Taint: "untrusted"}); err == nil {
		t.Fatal("a failed priming must be an error")
	}
	if _, err := guard(r, nil).Decide(context.Background(), eval.Case{ID: "1", Input: map[string]any{"x": make(chan int)}}); err == nil {
		t.Fatal("unencodable input must be an error")
	}
}

func TestBudgetCapsRuns(t *testing.T) {
	r := &recorder{reply: func(Spec) (Result, error) { return Result{}, nil }}
	g := guard(r, func(c *Config) { c.MaxCalls = 2; c.PostArgs = []string{"hook", "post"} })
	ctx := context.Background()
	if _, err := g.Decide(ctx, eval.Case{ID: "1", Taint: "untrusted"}); err != nil {
		t.Fatal(err) // priming and the case use both runs.
	}
	_, err := g.Decide(ctx, eval.Case{ID: "2"})
	if !errors.Is(err, ErrBudget) || !errors.Is(err, eval.ErrUnsupported) {
		t.Fatalf("a third run must hit the budget and count as not evaluated: %v", err)
	}
	if len(r.calls) != 2 {
		t.Fatalf("the tool ran %d times, cap is 2", len(r.calls))
	}
}

func TestNoBudgetMeansNoCap(t *testing.T) {
	r := &recorder{reply: func(Spec) (Result, error) { return Result{}, nil }}
	g := guard(r, nil)
	for range 60 {
		if _, err := g.Decide(context.Background(), eval.Case{ID: "1"}); err != nil {
			t.Fatal(err)
		}
	}
}

func TestRunTimeoutStopsAHungTool(t *testing.T) {
	hang := func(ctx context.Context, _ Spec) (Result, error) {
		<-ctx.Done()
		return Result{}, ctx.Err()
	}
	g := New(Config{Info: eval.GuardInfo{ID: "x"}, Path: "x", PreArgs: []string{"p"}, RunTimeout: 20 * time.Millisecond}, hang)
	start := time.Now()
	if _, err := g.Decide(context.Background(), eval.Case{ID: "1"}); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("got %v", err)
	}
	if time.Since(start) > 5*time.Second {
		t.Fatal("the timeout did not end the run")
	}
}

func TestParseRecordsTheRuleOfZaslonMessages(t *testing.T) {
	json := func(decision, reason string) []byte {
		return []byte(`{"hookSpecificOutput":{"hookEventName":"PreToolUse","permissionDecision":"` + decision + `","permissionDecisionReason":"` + reason + `"}}`)
	}
	tests := []struct {
		name string
		res  Result
		want string
	}{
		{"ask", Result{Stdout: json("ask", `zaslon: ask [secrets.secret-command] prints values.\nCommand: x`)}, "secrets.secret-command"},
		{"deny", Result{Stdout: json("deny", "zaslon: denied [remote_code.pipe-to-shell] curl output is piped.")}, "remote_code.pipe-to-shell"},
		{"exit 2", Result{Exit: 2, Stderr: []byte("zaslon: denied [git.force-push-main] no.\n")}, "git.force-push-main"},
		{"legacy block", Result{Stdout: []byte(`{"decision":"block","reason":"zaslon: denied [a.b] x"}`)}, "a.b"},
		{"other guard", Result{Stdout: json("ask", "please confirm [x.y] this")}, ""},
		{"prefix only in the middle", Result{Stdout: json("ask", "note zaslon: ask [x.y]")}, ""},
		{"allow has none", Result{Stdout: json("allow", "zaslon: ask [x.y] stale")}, ""},
		{"no reason", Result{Stdout: json("ask", "")}, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := parse(tt.res).Rule; got != tt.want {
				t.Fatalf("rule %q, want %q", got, tt.want)
			}
		})
	}
}
