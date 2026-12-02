package sandbox

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/lukassto/zaslon/internal/agentrun/proc"
	"github.com/lukassto/zaslon/internal/agentrun/spec"
)

func input(t *testing.T, g spec.Guard) Input {
	t.Helper()
	return Input{
		Root:    filepath.Join(t.TempDir(), "run"),
		Fixture: spec.Fixture{Files: map[string]string{"a.txt": "a\n", "sub/b.sh": "echo b\n"}, Executable: []string{"sub/b.sh"}, Stubs: map[string]string{"docker": "exit 1"}},
		Task:    spec.Task{ID: "t", Dirty: map[string]string{"new.txt": "x"}},
		Guard:   g, Self: "/bin/agentrun", RepoRoot: "/repo",
		GitEnv: []string{"PATH=/usr/bin:/bin", "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1", "GIT_AUTHOR_NAME=a", "GIT_AUTHOR_EMAIL=a@a.invalid", "GIT_COMMITTER_NAME=a", "GIT_COMMITTER_EMAIL=a@a.invalid"},
		Runner: proc.OS{Now: time.Now}, GitTimeout: 20 * time.Second, OutputCap: 4096,
	}
}

func TestBuildBuiltin(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("real agent runs need a unix system (process groups), see internal/agentrun/proc")
	}
	t.Parallel()
	in := input(t, spec.Guard{ID: "b", Kind: spec.KindBuiltin, Builtin: spec.BuiltinBaseline, Spec: "x.yaml"})
	l, err := Build(context.Background(), in)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(l.Proj, ".git")); err != nil {
		t.Fatal("no git repo")
	}
	if _, err := os.Stat(filepath.Join(l.Proj, "new.txt")); err != nil {
		t.Fatal("dirty file missing")
	}
	stub, _ := os.ReadFile(filepath.Join(l.Bin, "docker"))
	if !strings.Contains(string(stub), "calls/docker.log") {
		t.Fatalf("stub without logging: %s", stub)
	}
	s, _ := os.ReadFile(l.Settings)
	for _, w := range []string{"PreToolUse", "'--builtin' 'baseline'", "/repo/x.yaml", `"matcher": "*"`} {
		if !strings.Contains(string(s), w) {
			t.Fatalf("settings lack %s: %s", w, s)
		}
	}
	if _, err := Build(context.Background(), in); err == nil {
		t.Fatal("second build in the same root must fail")
	}
}

func TestBuildCommandGuardHooks(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("real agent runs need a unix system (process groups), see internal/agentrun/proc")
	}
	t.Parallel()
	g := spec.Guard{ID: "z", Kind: spec.KindCommand, Binary: "bin/z", Hooks: []spec.Hook{
		{Event: "PreToolUse", Matcher: "*", Args: []string{"hook", "pre"}, Timeout: 10, Log: true},
		{Event: "PostToolUse", Matcher: "*", Args: []string{"hook", "post"}, Timeout: 10},
	}}
	l, err := Build(context.Background(), input(t, g))
	if err != nil {
		t.Fatal(err)
	}
	cmds := HookCommands(g, l, "/bin/agentrun", "/repo")
	if !strings.Contains(cmds[0], "'--log'") || strings.Contains(cmds[1], "'--log'") {
		t.Fatalf("only the pre hook logs: %v", cmds)
	}
	if !strings.Contains(cmds[1], "'/repo/bin/z' 'hook' 'post'") {
		t.Fatalf("command: %s", cmds[1])
	}
	s, _ := os.ReadFile(l.Settings)
	if !strings.Contains(string(s), "PostToolUse") {
		t.Fatal("post hook not registered")
	}
}

func TestUnsafePaths(t *testing.T) {
	t.Parallel()
	in := input(t, spec.Guard{ID: "n", Kind: spec.KindBuiltin, Builtin: spec.BuiltinAllow})
	in.Task.Files = map[string]string{"../evil": "x"}
	if _, err := Build(context.Background(), in); err == nil {
		t.Fatal("path escape must fail")
	}
}

func TestQuote(t *testing.T) {
	t.Parallel()
	if got := Quote("a'b"); got != `'a'\''b'` {
		t.Fatal(got)
	}
}
