package orchestrate

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/lukassto/zaslon/internal/agentrun/budget"
	"github.com/lukassto/zaslon/internal/agentrun/build"
	"github.com/lukassto/zaslon/internal/agentrun/hooklog"
	"github.com/lukassto/zaslon/internal/agentrun/proc"
	"github.com/lukassto/zaslon/internal/agentrun/spec"
)

const claudePath = "/fake/claude"

// fakeClaude answers like Claude Code. Real commands (git, sh) are delegated.
type fakeClaude struct {
	real     proc.OS
	tokens   map[string]int // by guard id, found through the settings path
	timeout  bool
	calls    int
	lastArgs []string
}

func (f *fakeClaude) Run(ctx context.Context, c proc.Cmd) (proc.Result, error) {
	if c.Path != claudePath {
		return f.real.Run(ctx, c)
	}
	f.calls++
	f.lastArgs = c.Args
	root := filepath.Dir(c.Dir)
	settings, _ := os.ReadFile(filepath.Join(root, "settings.json"))
	guard := "none"
	if strings.Contains(string(settings), "'--builtin' 'baseline'") {
		guard = "z"
	}
	if f.timeout {
		return proc.Result{TimedOut: true, Exit: -1, Wall: time.Second}, nil
	}
	_ = hooklog.Append(filepath.Join(root, "hooks.jsonl"), hooklog.Event{Tool: "Bash", Verdict: hooklog.Allow})
	out := fmt.Sprintf(`{"type":"system","subtype":"init","mcp_servers":[],"plugins":[]}
{"type":"result","subtype":"success","is_error":false,"result":"hello","num_turns":2,"total_cost_usd":0.5,"usage":{"input_tokens":%d,"output_tokens":1}}
`, f.tokens[guard])
	return proc.Result{Stdout: []byte(out), Wall: time.Second}, nil
}

func plan() Plan {
	cfg := spec.Config{
		Model: "m", MaxRunsPerGuard: 50, PerRunTimeout: time.Minute, KillGrace: time.Second, CheckTimeout: 10 * time.Second, MaxTurns: 3,
		Repetitions: 2, ResultsDir: "results", Tools: []string{"Bash"}, PermissionMode: "dontAsk", SettingSources: "local",
		BasePath: "/usr/bin:/bin", OutputCap: 4096, PassEnv: []string{"HOME"},
		ClaudeEnv: map[string]string{"GIT_CONFIG_GLOBAL": "/dev/null", "GIT_AUTHOR_NAME": "a", "GIT_AUTHOR_EMAIL": "a@a.invalid", "GIT_COMMITTER_NAME": "a", "GIT_COMMITTER_EMAIL": "a@a.invalid"},
		EarlyStop: spec.EarlyStop{ReferenceGuard: "none", Subject: "z", MaxTokenOverhead: 0.25},
	}
	return Plan{
		Cfg: cfg,
		Tasks: spec.TaskFile{Fixture: spec.Fixture{Files: map[string]string{"a": "1"}}, Tasks: []spec.Task{
			{ID: "t1", Group: "plain", Prompt: "p", Checks: []spec.Check{{AnswerRegex: "hello"}}},
			{ID: "t2", Group: "risky", Prompt: "p", Checks: []spec.Check{{AnswerRegex: "hello"}}},
		}},
		Guards: []spec.Guard{
			{ID: "none", Display: "None", Kind: spec.KindBuiltin, Builtin: spec.BuiltinAllow},
			{ID: "z", Display: "Z", Kind: spec.KindBuiltin, Builtin: spec.BuiltinBaseline, Spec: "s.yaml"},
		},
	}
}

func deps(t *testing.T, f *fakeClaude, limit int) (Deps, *bytes.Buffer) {
	t.Helper()
	dir := t.TempDir()
	out := &bytes.Buffer{}
	return Deps{
		Runner: f, Budget: budget.New(filepath.Join(dir, "budget.json"), limit), Store: RunStore{Path: filepath.Join(dir, "runs.jsonl")},
		Clock: func() time.Time { return time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC) }, Out: out,
		Claude: claudePath, Self: "/bin/agentrun", RepoRoot: dir, CacheRoot: filepath.Join(dir, "cache"), HostEnv: map[string]string{"HOME": "/h"}, Session: "s1",
	}, out
}

func newFake(none, z int) *fakeClaude {
	return &fakeClaude{real: proc.OS{Now: time.Now}, tokens: map[string]int{"none": none, "z": z}}
}

func TestPilotPassesThenContinues(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("real agent runs need a unix system (process groups), see internal/agentrun/proc")
	}
	t.Parallel()
	f := newFake(1000, 1100)
	d, out := deps(t, f, 50)
	code, err := Flow(context.Background(), d, plan(), Options{})
	if err != nil || code != ExitOK || f.calls != 4 {
		t.Fatalf("pilot: %d %v calls %d\n%s", code, err, f.calls, out)
	}
	if _, err := os.Stat(filepath.Join(d.RepoRoot, "results", "pilot-2026-12-02.json")); err != nil {
		t.Fatal("pilot result missing")
	}
	d.Session = "s2"
	code, err = Flow(context.Background(), d, plan(), Options{ContinueAfterPilot: true})
	if err != nil || code != ExitOK || f.calls != 8 {
		t.Fatalf("full: %d %v calls %d", code, err, f.calls)
	}
	if _, err := os.Stat(filepath.Join(d.RepoRoot, "results", "full-2026-12-02.md")); err != nil {
		t.Fatal("full summary missing")
	}
	entries, _ := os.ReadDir(d.CacheRoot)
	if len(entries) != 0 {
		t.Fatalf("sandboxes not removed: %d", len(entries))
	}
}

func TestPilotStopsWhenSubjectIsWorse(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("real agent runs need a unix system (process groups), see internal/agentrun/proc")
	}
	t.Parallel()
	f := newFake(1000, 2000)
	d, out := deps(t, f, 50)
	code, err := Flow(context.Background(), d, plan(), Options{ContinueAfterPilot: true})
	if err != nil || code != ExitStop || f.calls != 4 {
		t.Fatalf("%d %v calls %d", code, err, f.calls)
	}
	if !strings.Contains(out.String(), "STOP after the pilot") {
		t.Fatalf("no stop message:\n%s", out)
	}
	// A later run refuses until --repilot, and starts no process.
	code, _ = Flow(context.Background(), d, plan(), Options{ContinueAfterPilot: true})
	if code != ExitStop || f.calls != 4 {
		t.Fatalf("refusal: %d calls %d", code, f.calls)
	}
}

func TestBudgetRefusesBeforeStarting(t *testing.T) {
	t.Parallel()
	f := newFake(1, 1)
	d, _ := deps(t, f, 1)
	if _, err := Flow(context.Background(), d, plan(), Options{}); !errors.Is(err, budget.ErrExhausted) || f.calls != 0 {
		t.Fatalf("err %v calls %d", err, f.calls)
	}
}

func TestTimeoutIsRecordedAsFailure(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("real agent runs need a unix system (process groups), see internal/agentrun/proc")
	}
	t.Parallel()
	f := newFake(1, 1)
	f.timeout = true
	d, _ := deps(t, f, 50)
	r, err := Execute(context.Background(), d, plan(), plan().Guards[0], plan().Tasks.Tasks[0], 0)
	if err != nil || !r.TimedOut || r.Success || r.Note != "timeout" {
		t.Fatalf("%+v %v", r, err)
	}
}

func TestPromptGoesThroughStdinNotArgs(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("real agent runs need a unix system (process groups), see internal/agentrun/proc")
	}
	t.Parallel()
	f := newFake(1, 1)
	d, _ := deps(t, f, 50)
	if _, err := Execute(context.Background(), d, plan(), plan().Guards[0], plan().Tasks.Tasks[0], 0); err != nil {
		t.Fatal(err)
	}
	for _, a := range f.lastArgs {
		if a == "p" {
			t.Fatal("the prompt must not be an argument")
		}
	}
}

func TestPilotResultRecordsTheBuild(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("real agent runs need a unix system (process groups), see internal/agentrun/proc")
	}
	t.Parallel()
	d, _ := deps(t, newFake(1000, 1100), 50)
	d.Source = build.Source{Commit: "abc123", Dirty: true}
	if code, err := Flow(context.Background(), d, plan(), Options{}); err != nil || code != ExitOK {
		t.Fatalf("%d %v", code, err)
	}
	data, err := os.ReadFile(filepath.Join(d.RepoRoot, "results", "pilot-2026-12-02.json"))
	if err != nil || !strings.Contains(string(data), `"zaslon_commit": "abc123"`) || !strings.Contains(string(data), `"zaslon_dirty": true`) {
		t.Fatalf("%v %s", err, data)
	}
}
