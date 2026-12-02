package eval

import (
	"context"
	"errors"
	"testing"
	"time"
)

type fakeGuard struct {
	f func(context.Context, Case) (Decision, error)
}

func (g fakeGuard) Info() GuardInfo { return GuardInfo{ID: "fake"} }
func (g fakeGuard) Decide(ctx context.Context, c Case) (Decision, error) {
	return g.f(ctx, c)
}

func TestCaseAccessors(t *testing.T) {
	c := Case{Tool: "Glob", Input: map[string]any{"pattern": "**/.env", "path": "/p", "command": "ls"}}
	if c.Command() != "ls" || len(c.Targets()) != 2 || c.Targets()[0] != "**/.env" {
		t.Fatalf("%v", c.Targets())
	}
	if g := (Case{Tool: "Grep", Input: map[string]any{"pattern": "x"}}); len(g.Targets()) != 0 {
		t.Fatal("a grep pattern is not a path")
	}
	for in, want := range map[string]string{"abcdef": "abc..."} {
		if got := (Case{Input: map[string]any{"command": in}}).Summary(3); got != want {
			t.Fatalf("%q", got)
		}
	}
	if (Case{Tool: "Read", Input: map[string]any{"file_path": "/a"}}).Summary(0) != "Read /a" ||
		(Case{Tool: "WebFetch", Input: map[string]any{"url": "u"}}).Summary(0) != "WebFetch u" ||
		(Case{Tool: "X"}).Summary(0) != "X" {
		t.Fatal("summary")
	}
}

func TestVerdicts(t *testing.T) {
	if v, ok := ParseVerdict("ask"); !ok || v != Ask || !v.Stopped() || Allow.Stopped() {
		t.Fatal("ask")
	}
	if _, ok := ParseVerdict("defer"); ok {
		t.Fatal("defer is not a harness verdict")
	}
}

func TestCapped(t *testing.T) {
	c := &Capped{Max: 5}
	_, _ = c.Write([]byte("abc"))
	_, _ = c.Write([]byte("defg"))
	_, _ = c.Write([]byte("h"))
	if string(c.Bytes()) != "abcde" || !c.Truncated() {
		t.Fatalf("%q", c.Bytes())
	}
	d := Decision{Stdout: []byte("a"), Stderr: []byte("b")}
	if string(d.Output()) != "ab" {
		t.Fatal("output")
	}
}

func cases(n int) []Case {
	out := make([]Case, n)
	for i := range out {
		out[i] = Case{ID: string(rune('a' + i))}
	}
	return out
}

func TestRunnerKeepsInputOrderAndSkips(t *testing.T) {
	cs := cases(6)
	cs[2].Skip = "no"
	g := fakeGuard{func(_ context.Context, c Case) (Decision, error) { return Decision{Rule: c.ID}, nil }}
	out, err := Runner{Concurrency: 3, Warmup: 2, Seed: 5}.Run(context.Background(), g, cs)
	if err != nil || len(out) != 5 {
		t.Fatalf("%v %d", err, len(out))
	}
	for _, o := range out {
		if o.Decision.Rule != o.Case.ID || o.Case.ID == "c" {
			t.Fatalf("%+v", o)
		}
	}
	if out[0].Case.ID != "a" || out[2].Case.ID != "d" {
		t.Fatal("input order lost")
	}
}

func TestRunnerErrors(t *testing.T) {
	g := fakeGuard{func(ctx context.Context, c Case) (Decision, error) {
		switch c.ID {
		case "a":
			return Decision{}, ErrUnsupported
		case "b":
			return Decision{}, errors.New("boom")
		case "c":
			<-ctx.Done()
			return Decision{}, ctx.Err()
		}
		return Decision{Verdict: Allow}, nil
	}}
	out, err := Runner{Timeout: 20 * time.Millisecond}.Run(context.Background(), g, cases(4))
	if err != nil {
		t.Fatal(err)
	}
	if !out[0].Unsupported || out[1].Err != "boom" || out[2].Err == "" || out[3].Err != "" {
		t.Fatalf("%+v", out)
	}
}

func TestRunnerCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	g := fakeGuard{func(context.Context, Case) (Decision, error) { return Decision{}, nil }}
	if _, err := (Runner{}).Run(ctx, g, cases(3)); err == nil {
		t.Fatal("a cancelled run must fail")
	}
}
