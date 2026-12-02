package main

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lukassto/zaslon/internal/app"
	"github.com/lukassto/zaslon/internal/cli"
	"github.com/lukassto/zaslon/internal/config"
	"github.com/lukassto/zaslon/internal/hook"
	"github.com/lukassto/zaslon/internal/messages"
	"github.com/lukassto/zaslon/internal/policy"
	"github.com/lukassto/zaslon/internal/taint"
	"github.com/lukassto/zaslon/internal/trust"
)

// The real engine satisfies the consumer side interface of the app layer.
var _ app.Judge = (*policy.Engine)(nil)

func engineFor(t *testing.T, preset string, examples bool) app.Judge {
	t.Helper()
	cfg, err := config.Defaults()
	if err != nil {
		t.Fatal(err)
	}
	cfg.Preset = preset
	dir := t.TempDir()
	j, err := newEngine(cli.EngineInput{
		Config: cfg, Home: "/home/u",
		UserPolicy:    filepath.Join(dir, "policy.yml"),
		ProjectPolicy: filepath.Join(dir, "project.yml"),
		Trust:         trust.Open(nopFS{}, filepath.Join(dir, "trust.json")),
		CheckExamples: examples,
	})
	if err != nil {
		t.Fatalf("preset %s: %v", preset, err)
	}
	return j
}

type nopFS struct{}

func (nopFS) ReadFile(string) ([]byte, error)             { return nil, context.Canceled }
func (nopFS) WriteFile(string, []byte, fs.FileMode) error { return nil }

func TestRealEnginePerPreset(t *testing.T) {
	for _, preset := range []string{"strict", "balanced", "guardrails"} {
		t.Run(preset, func(t *testing.T) {
			j := engineFor(t, preset, false)
			if d := j.Evaluate(policy.Call{Tool: "Bash", Command: "ls", Cwd: "/w"}, taint.State{}); d.Verdict != policy.Allow {
				t.Errorf("ls = %+v", d)
			}
			if d := j.Evaluate(policy.Call{Tool: "Bash", Command: "cat ~/.aws/credentials", Cwd: "/w", Home: "/home/u"}, taint.State{}); d.Verdict == policy.Allow {
				t.Errorf("reading credentials was allowed: %+v", d)
			}
		})
	}
}

func TestNewEngineRejectsUnknownPreset(t *testing.T) {
	cfg, _ := config.Defaults()
	cfg.Preset = "loose"
	if _, err := newEngine(cli.EngineInput{Config: cfg}); err == nil {
		t.Error("an unknown preset was accepted")
	}
}

// The app layer on top of the real engine gives the documented answers and
// formats them the way agents are told to expect.
func TestAppLayerWithRealEngine(t *testing.T) {
	msg, err := messages.Default()
	if err != nil {
		t.Fatal(err)
	}
	ev, err := app.New(app.Deps{
		Judge: engineFor(t, "balanced", false), Taint: memTaint{}, Msg: msg,
		Call: app.CallContext{Home: "/home/u", ProjectDir: "/w"},
	})
	if err != nil {
		t.Fatal(err)
	}
	in, err := hook.ParseInputBytes([]byte(`{"hook_event_name":"PreToolUse","cwd":"/w","tool_name":"Read","tool_input":{"file_path":"/w/.env"}}`))
	if err != nil {
		t.Fatal(err)
	}
	d := ev.PreToolUse(context.Background(), in)
	if d.Verdict != hook.VerdictAsk && d.Verdict != hook.VerdictDeny {
		t.Errorf("reading .env = %+v", d)
	}
	if got := hook.FormatReason(d, ""); !strings.HasPrefix(got, "zaslon: ") {
		t.Errorf("reason = %q", got)
	}
}

type memTaint struct{}

func (memTaint) Get(string) (taint.State, error) { return taint.State{}, nil }
func (memTaint) Mark(string, taint.Source) error { return nil }

// The built-in rules carry examples of what they match and what they do not.
// `zaslon doctor` checks them, and so does this test.
func TestBuiltinRuleExamplesHold(t *testing.T) {
	for _, preset := range []string{"strict", "balanced", "guardrails"} {
		engineFor(t, preset, true)
	}
}

func TestMakeTempDirCreatesAndRemoves(t *testing.T) {
	dir, cleanup, err := makeTempDir("zaslon-wire-*")
	if err != nil {
		t.Fatal(err)
	}
	if fi, err := os.Stat(dir); err != nil || !fi.IsDir() {
		t.Fatalf("directory missing: %v", err)
	}
	cleanup()
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Errorf("directory still there: %v", err)
	}
	if _, _, err := makeTempDir("bad/pattern"); err == nil {
		t.Error("a pattern with a path separator was accepted")
	}
}

func TestOpenTTYEitherOpensOrRefuses(t *testing.T) {
	rc, err := openTTY()
	if err != nil {
		if rc != nil {
			t.Error("a failed open returned a reader")
		}
		return
	}
	_ = rc.Close()
}

func TestBuildEnvWiresEveryPort(t *testing.T) {
	env, err := buildEnv("")
	if err != nil {
		t.Fatal(err)
	}
	if env.FS == nil || env.Fetcher == nil || env.Engine == nil || env.Tty == nil || env.TtySecret == nil || env.Msg == nil || env.TempDir == nil {
		t.Errorf("unwired port in %+v", env)
	}
	if env.Platform.GOOS == "" {
		t.Error("platform has no GOOS")
	}
}
