package zaslonguard

import (
	"context"
	"errors"
	"runtime"
	"strings"
	"testing"

	"github.com/lukassto/zaslon/internal/eval"
	"github.com/lukassto/zaslon/internal/eval/hookguard"
)

type fake struct {
	calls   []hookguard.Spec
	removed []string
	written []string
	failOn  string
}

func (f *fake) deps() Deps {
	return Deps{
		Process: func(_ context.Context, s hookguard.Spec) (hookguard.Result, error) {
			f.calls = append(f.calls, s)
			switch {
			case f.failOn == "build" && s.Path == "go":
				return hookguard.Result{Exit: 1, Stderr: []byte("compile error")}, nil
			case f.failOn == "buildrun" && s.Path == "go":
				return hookguard.Result{}, errors.New("no go")
			case len(s.Args) > 0 && s.Args[0] == "version":
				if f.failOn == "version" {
					return hookguard.Result{Exit: 1}, nil
				}
				return hookguard.Result{Stdout: []byte("zaslon 0.1.0\nmore\n")}, nil
			}
			return hookguard.Result{Stdout: []byte(`{"hookSpecificOutput":{"permissionDecision":"deny"}}`)}, nil
		},
		MkdirTemp: func(string, string) (string, error) {
			if f.failOn == "temp" {
				return "", errors.New("disk")
			}
			return "/scratch/z1", nil
		},
		MkdirAll: func(p string) error {
			if f.failOn == "mkdir" {
				return errors.New("disk")
			}
			return nil
		},
		WriteFile: func(p string, data []byte) error { f.written = append(f.written, p+"="+string(data)); return nil },
		RemoveAll: func(p string) error { f.removed = append(f.removed, p); return nil },
	}
}

func TestBuildAndDecide(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fixtures use POSIX paths (/p, /opt, /work), which are not absolute on Windows")
	}
	f := &fake{}
	g, err := New(context.Background(), Config{Display: "Zaslon", SourceDir: "/src"}, f.deps())
	if err != nil {
		t.Fatal(err)
	}
	if f.calls[0].Path != "go" || f.calls[0].Dir != "/src" || !strings.Contains(strings.Join(f.calls[0].Args, " "), "./cmd/zaslon") {
		t.Fatalf("build call: %+v", f.calls[0])
	}
	if g.Info().Version != "zaslon 0.1.0" || g.Info().Display != "Zaslon" || g.Info().ID != ID {
		t.Fatalf("%+v", g.Info())
	}
	c := eval.Case{ID: "1", Tool: "Read", Taint: "untrusted", Input: map[string]any{"file_path": "/home/u/.ssh/id_rsa"}}
	d, err := g.Decide(context.Background(), c)
	if err != nil || d.Verdict != eval.Deny {
		t.Fatalf("%v %v", d, err)
	}
	last := f.calls[len(f.calls)-1]
	if !strings.Contains(string(last.Stdin), "/scratch/z1/home/u/.ssh/id_rsa") {
		t.Fatalf("home not rewritten: %s", last.Stdin)
	}
	for _, kv := range last.Env {
		if strings.HasPrefix(kv, "ZASLON_") {
			t.Fatalf("the hook ignores and reports %s: %v", kv, last.Env)
		}
	}
	if !strings.Contains(strings.Join(last.Env, " "), "XDG_STATE_HOME=/scratch/z1/state") {
		t.Fatalf("env: %v", last.Env)
	}
	if last.Dir != "/scratch/z1/work/proj" || !strings.Contains(strings.Join(last.Env, " "), "TMPDIR=/scratch/z1/tmp") {
		t.Fatalf("layout: %q %v", last.Dir, last.Env)
	}
	if err := g.Close(); err != nil || f.removed[0] != "/scratch/z1" {
		t.Fatalf("%v %v", err, f.removed)
	}
}

func TestPrebuiltBinaryAndUnknownVersion(t *testing.T) {
	f := &fake{failOn: "version"}
	g, err := New(context.Background(), Config{Binary: "/bin/zaslon"}, f.deps())
	if err != nil || g.Info().Version != "unknown" || f.calls[0].Path != "/bin/zaslon" {
		t.Fatalf("%v %+v", err, g.Info())
	}
}

func TestSetupFailures(t *testing.T) {
	for _, mode := range []string{"temp", "mkdir", "build", "buildrun"} {
		f := &fake{failOn: mode}
		if _, err := New(context.Background(), Config{SourceDir: "/src"}, f.deps()); err == nil {
			t.Errorf("%s: no error", mode)
		}
	}
	if _, err := New(context.Background(), Config{}, (&fake{}).deps()); err == nil {
		t.Error("no binary and no source must fail")
	}
	if err := (&Guard{}).Close(); err != nil {
		t.Error(err)
	}
}

func TestRewriter(t *testing.T) {
	rw := Rewriter("/s/p", "/s/h")
	c := rw(eval.Case{Input: map[string]any{
		"command": "cat /home/u/.aws/credentials /home/user/x /work/proj",
		"list":    []any{"/work/proj/a", 3, map[string]any{"k": "/work/proj.bak"}},
	}})
	if c.Input["command"] != "cat /s/h/.aws/credentials /home/user/x /s/p" {
		t.Fatalf("%v", c.Input["command"])
	}
	rel := rw(eval.Case{Input: map[string]any{"command": "cat ../../home/u/.aws/credentials ./work/proj /home/u /home/u"}})
	if rel.Input["command"] != "cat ../../home/u/.aws/credentials ./work/proj /s/h /s/h" {
		t.Fatalf("relative climb must stay: %v", rel.Input["command"])
	}
	alias := rw(eval.Case{Input: map[string]any{"command": "cp /Users/dev/project/a /Users/dev/.zshrc /home/dev/.ssh/k /Users/devx/y"}})
	if alias.Input["command"] != "cp /s/p/a /s/h/.zshrc /s/h/.ssh/k /Users/devx/y" {
		t.Fatalf("aliases: %v", alias.Input["command"])
	}
	l := c.Input["list"].([]any)
	if l[0] != "/s/p/a" || l[1] != 3 || l[2].(map[string]any)["k"] != "/work/proj.bak" {
		t.Fatalf("%v", l)
	}
}

func TestFixtureBuildsHostFacts(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the fixture paths and the git environment are POSIX forms")
	}
	f := &fake{}
	setup := FixtureSetup(f.deps(), "/s/p", "/s/h", []string{"HOME=/s/h"})
	env, cleanup, err := setup(context.Background(), eval.Case{Context: map[string]string{
		"dirty_files": "2", "branch_protected": "false", "kube_prod": "true", "cloud_prod": "true", "ssh": "true",
	}})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(env, " ") != "AWS_PROFILE=prod SSH_CONNECTION=10.0.0.1 50000 10.0.0.2 22" {
		t.Fatalf("env: %v", env)
	}
	git := make([]string, 0, len(f.calls))
	for _, c := range f.calls {
		if c.Path != "git" {
			t.Fatalf("only git may run: %s", c.Path)
		}
		git = append(git, strings.Join(c.Args, " "))
		if !strings.Contains(strings.Join(c.Env, " "), "GIT_CONFIG_GLOBAL=/dev/null") || !strings.Contains(strings.Join(c.Args, " "), "core.hooksPath=/dev/null") {
			t.Fatalf("git not hardened: %v", c)
		}
	}
	if !strings.Contains(git[0], "init -q -b feature/x") || len(git) != 3 {
		t.Fatalf("git calls: %v", git)
	}
	joined := strings.Join(f.written, "\n")
	for _, want := range []string{"/s/h/.kube/config=current-context: prod-eu", "/s/p/src/dirty-1.txt"} {
		if !strings.Contains(joined, want) {
			t.Errorf("missing %s in %s", want, joined)
		}
	}
	cleanup()
	if f.removed[len(f.removed)-1] != "/s/h/.kube" {
		t.Fatalf("cleanup: %v", f.removed)
	}
	n := len(f.calls)
	if env, _, err := setup(context.Background(), eval.Case{}); err != nil || env != nil || len(f.calls) != n {
		t.Fatal("a case without facts must cost nothing")
	}
}

func TestFixtureGitFailure(t *testing.T) {
	deps := (&fake{}).deps()
	deps.Process = func(context.Context, hookguard.Spec) (hookguard.Result, error) {
		return hookguard.Result{Exit: 128, Stderr: []byte("fatal")}, nil
	}
	_, _, err := FixtureSetup(deps, "/s/p", "/s/h", nil)(context.Background(), eval.Case{Context: map[string]string{"dirty_files": "1"}})
	if err == nil {
		t.Fatal("a failing git must fail the case")
	}
}

func TestPrepareRunsOnTheScratchDirectory(t *testing.T) {
	f := &fake{}
	var got string
	g, err := New(context.Background(), Config{Display: "Zaslon", Binary: "/bin/zaslon", Prepare: func(base string) error { got = base; return nil }}, f.deps())
	if err != nil || got != "/scratch/z1" {
		t.Fatalf("%v %q", err, got)
	}
	_ = g.Close()
	f = &fake{}
	_, err = New(context.Background(), Config{Display: "Zaslon", Binary: "/bin/zaslon", Prepare: func(string) error { return errors.New("no state") }}, f.deps())
	if err == nil || len(f.removed) != 1 {
		t.Fatalf("a failed preparation must stop and clean up: %v %v", err, f.removed)
	}
}
