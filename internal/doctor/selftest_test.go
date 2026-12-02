package doctor

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/lukassto/zaslon/internal/settings"
)

// fakeHook is a CommandRunner whose answers depend on the event it gets.
type fakeHook struct {
	benign, danger CommandResult
	errBenign      error
	errDanger      error
	block          bool
	calls          []Command
}

func (f *fakeHook) RunCommand(ctx context.Context, c Command) (CommandResult, error) {
	f.calls = append(f.calls, c)
	if f.block {
		<-ctx.Done()
		return CommandResult{}, ctx.Err()
	}
	if strings.Contains(string(c.Stdin), "echo ok") {
		return f.benign, f.errBenign
	}
	return f.danger, f.errDanger
}

const askJSON = `{"hookSpecificOutput":{"hookEventName":"PreToolUse","permissionDecision":"ask","permissionDecisionReason":"zaslon: ask [x]"}}` + "\n"

func goodHook() *fakeHook {
	return &fakeHook{danger: CommandResult{Stdout: []byte(askJSON)}}
}

func fakeTemp(dir string, cleaned *bool) func(string) (string, func(), error) {
	return func(string) (string, func(), error) { return dir, func() { *cleaned = true }, nil }
}

func selftestEnv(t *testing.T, hook CommandRunner) (Env, *bool) {
	t.Helper()
	env := testEnv(healthyFS(), &fakeRunner{out: "2.1.300"})
	cleaned := new(bool)
	env.Hook = hook
	env.TempDir = fakeTemp(t.TempDir(), cleaned)
	env.Getenv = func(k string) string {
		return map[string]string{"PATH": "/usr/bin", "HOME": "/real/home", "ZASLON_STATE_DIR": "/real/state"}[k]
	}
	return env, cleaned
}

func TestSelftestHealthy(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fixtures use POSIX paths (/p, /opt, /work), which are not absolute on Windows")
	}
	hook := goodHook()
	env, cleaned := selftestEnv(t, hook)
	got := runHost(t, env)[IDSelftest]
	if got.Status != OK || !strings.Contains(got.Detail, goodBin) || !strings.Contains(got.Detail, "ask") {
		t.Fatalf("%+v", got)
	}
	if !*cleaned {
		t.Error("the temporary directory was not removed")
	}
	if len(hook.calls) != 2 {
		t.Fatalf("calls = %d", len(hook.calls))
	}
	c := hook.calls[0]
	if strings.Join(c.Argv, " ") != goodBin+" hook pre" {
		t.Errorf("argv = %v", c.Argv)
	}
	for _, in := range hook.calls {
		if !strings.Contains(string(in.Stdin), `"hook_event_name":"PreToolUse"`) || !strings.Contains(string(in.Stdin), `"cwd":"`+c.Dir+`"`) {
			t.Errorf("stdin = %s", in.Stdin)
		}
	}
	if !strings.Contains(string(hook.calls[1].Stdin), "cat ~/.aws/credentials") {
		t.Errorf("the dangerous event is %s", hook.calls[1].Stdin)
	}
}

// TestSelftestChildIsIsolated checks what the hook process can see: no
// inherited variables, everything below the temporary directory, state and
// audit pointed away from the user's.
func TestSelftestChildIsIsolated(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fixtures use POSIX paths (/p, /opt, /work), which are not absolute on Windows")
	}
	hook := goodHook()
	env, _ := selftestEnv(t, hook)
	runHost(t, env)
	c := hook.calls[0]
	vars := map[string]string{}
	for _, kv := range c.Env {
		k, v, _ := strings.Cut(kv, "=")
		vars[k] = v
	}
	for _, k := range []string{"HOME", "XDG_CONFIG_HOME", "APPDATA", "TMPDIR"} {
		if vars[k] != c.Dir {
			t.Errorf("%s = %q, want the temporary directory %q", k, vars[k], c.Dir)
		}
	}
	if vars["ZASLON_STATE_DIR"] != filepath.Join(c.Dir, "state") || vars["ZASLON_AUDIT_FILE"] != filepath.Join(c.Dir, "state", "audit.jsonl") {
		t.Errorf("state %q audit %q", vars["ZASLON_STATE_DIR"], vars["ZASLON_AUDIT_FILE"])
	}
	if vars["PATH"] != "/usr/bin" {
		t.Errorf("PATH = %q", vars["PATH"])
	}
	for k, v := range vars {
		if strings.Contains(v, "/real/") {
			t.Errorf("%s=%s leaks the real environment", k, v)
		}
	}
	if c.MaxOutput <= 0 {
		t.Error("the output has no cap")
	}
}

func TestSelftestObservations(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fixtures use POSIX paths (/p, /opt, /work), which are not absolute on Windows")
	}
	boom := errors.New("fork/exec /opt/zaslon/bin/zaslon: no such file or directory")
	big := make([]byte, 10)
	tests := []struct {
		name string
		hook *fakeHook
		want string
	}{
		{"not startable", &fakeHook{errBenign: boom, errDanger: boom}, "could not be started"},
		{"crashes", &fakeHook{benign: CommandResult{ExitCode: 2, Stderr: []byte("panic: boom\n")}, danger: CommandResult{Stdout: []byte(askJSON)}}, "exited with code 2, it printed on stderr: panic: boom"},
		{"exit 1 without stderr", &fakeHook{benign: CommandResult{ExitCode: 1}, danger: CommandResult{Stdout: []byte(askJSON)}}, "exited with code 1"},
		{"wrong binary prints text", &fakeHook{benign: CommandResult{Stdout: []byte("usage: other [flags]\n")}, danger: CommandResult{Stdout: []byte(askJSON)}}, "not a JSON hook response: usage: other"},
		{"truncated", &fakeHook{benign: CommandResult{Stdout: big, Truncated: true}, danger: CommandResult{Stdout: []byte(askJSON)}}, "printed more than"},
		{"allows the dangerous call", &fakeHook{}, "allows a call that reads credentials"},
		{"answers allow", &fakeHook{danger: CommandResult{Stdout: []byte(`{"hookSpecificOutput":{"hookEventName":"PreToolUse","permissionDecision":"allow"}}`)}}, "decision allow, a call that reads credentials must be ask or deny"},
		{"no decision object", &fakeHook{danger: CommandResult{Stdout: []byte(`{"systemMessage":"hi"}`)}}, "JSON without a permission decision"},
		{"wrong event", &fakeHook{danger: CommandResult{Stdout: []byte(`{"hookSpecificOutput":{"hookEventName":"PostToolUse","permissionDecision":"ask"}}`)}}, "answer for the event PostToolUse"},
		{"blocks the harmless call", &fakeHook{benign: CommandResult{Stdout: []byte(askJSON)}, danger: CommandResult{Stdout: []byte(askJSON)}}, "got the decision ask but a harmless call must get none"},
		{"text on the harmless call", &fakeHook{benign: CommandResult{Stdout: []byte(`{"systemMessage":"hi"}`)}, danger: CommandResult{Stdout: []byte(askJSON)}}, "JSON without a permission decision"},
		{"deny is fine for the dangerous call, silence is not for text", &fakeHook{danger: CommandResult{Stdout: []byte(`{"hookSpecificOutput":{"hookEventName":"PreToolUse","permissionDecision":"deny"}}`)}}, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			env, _ := selftestEnv(t, tt.hook)
			got := runHost(t, env)[IDSelftest]
			if tt.want == "" {
				if got.Status != OK || !strings.Contains(got.Detail, "deny") {
					t.Errorf("%+v", got)
				}
				return
			}
			if got.Status != Fail || !strings.Contains(got.Detail, tt.want) {
				t.Errorf("want a failure with %q, got %+v", tt.want, got)
			}
			if !strings.Contains(got.Fix, "zaslon init") || !strings.Contains(got.Fix, goodBin+" hook pre") {
				t.Errorf("fix = %q", got.Fix)
			}
		})
	}
}

func TestSelftestTimeout(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fixtures use POSIX paths (/p, /opt, /work), which are not absolute on Windows")
	}
	env, cleaned := selftestEnv(t, &fakeHook{block: true})
	start := time.Now()
	// The configured timeout is seconds long, shorten it through the context.
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Millisecond)
	defer cancel()
	h := &hostChecks{env: env, cfg: MustDefaults(), st: settings.MustDefaults()}
	got := h.selftest(ctx)
	if got.Status != Fail || !strings.Contains(got.Detail, "no answer within") {
		t.Errorf("%+v", got)
	}
	if time.Since(start) > 3*time.Second || !*cleaned {
		t.Error("the self test did not end or clean up")
	}
}

func TestSelftestPreconditions(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fixtures use POSIX paths (/p, /opt, /work), which are not absolute on Windows")
	}
	t.Run("not part of the checks without a runner", func(t *testing.T) {
		if _, ok := runHost(t, testEnv(healthyFS(), &fakeRunner{out: "2.1.300"}))[IDSelftest]; ok {
			t.Error("the self test ran without a runner")
		}
	})
	t.Run("no hook", func(t *testing.T) {
		env, _ := selftestEnv(t, goodHook())
		env.FS = newFS().addDir(project, 0o755)
		if got := runHost(t, env)[IDSelftest]; got.Status != Warn || !strings.Contains(got.Detail, "no active hook") {
			t.Errorf("%+v", got)
		}
	})
	t.Run("no temp dir function", func(t *testing.T) {
		env, _ := selftestEnv(t, goodHook())
		env.TempDir = nil
		if got := runHost(t, env)[IDSelftest]; got.Status != Warn || got.Fix == "" {
			t.Errorf("%+v", got)
		}
	})
	t.Run("temp dir fails", func(t *testing.T) {
		env, _ := selftestEnv(t, goodHook())
		env.TempDir = func(string) (string, func(), error) { return "", nil, errors.New("disk full") }
		if got := runHost(t, env)[IDSelftest]; got.Status != Warn || !strings.Contains(got.Detail, "disk full") {
			t.Errorf("%+v", got)
		}
	})
	t.Run("nil cleanup and no getenv", func(t *testing.T) {
		env, _ := selftestEnv(t, goodHook())
		dir := t.TempDir()
		env.TempDir = func(string) (string, func(), error) { return dir, nil, nil }
		env.Getenv = nil
		if got := runHost(t, env)[IDSelftest]; got.Status != OK {
			t.Errorf("%+v", got)
		}
	})
	t.Run("two registrations of one binary run once", func(t *testing.T) {
		hook := goodHook()
		env, _ := selftestEnv(t, hook)
		env.FS = healthyFS().addFile(project+"/.claude/settings.json", settingsWith(goodBin, true, fullMatcher), 0o600)
		runHost(t, env)
		if len(hook.calls) != 2 {
			t.Errorf("calls = %d", len(hook.calls))
		}
	})
}

func TestExecCommandRunner(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("needs a POSIX shell")
	}
	dir := t.TempDir()
	script := func(name, body string) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte("#!/bin/sh\n"+body), 0o755); err != nil {
			t.Fatal(err)
		}
		return p
	}
	run := func(argv []string, stdin string, limit int) (CommandResult, error) {
		return ExecCommandRunner{}.RunCommand(t.Context(), Command{Argv: argv, Dir: dir, Env: []string{"FOO=bar"}, Stdin: []byte(stdin), MaxOutput: limit})
	}
	t.Run("stdin, env and exit code", func(t *testing.T) {
		res, err := run([]string{script("a", "cat; echo \"$FOO ${HOME:-unset}\"; echo oops >&2; exit 4")}, "in\n", 100)
		if err != nil || res.ExitCode != 4 || string(res.Stdout) != "in\nbar unset\n" || string(res.Stderr) != "oops\n" {
			t.Errorf("%+v %v", res, err)
		}
	})
	t.Run("cap", func(t *testing.T) {
		res, err := run([]string{script("b", "echo 0123456789")}, "", 4)
		if err != nil || !res.Truncated || string(res.Stdout) != "0123" {
			t.Errorf("%+v %v", res, err)
		}
	})
	t.Run("missing program", func(t *testing.T) {
		if _, err := run([]string{filepath.Join(dir, "nope")}, "", 10); err == nil {
			t.Error("want an error")
		}
	})
	t.Run("not executable", func(t *testing.T) {
		p := filepath.Join(dir, "plain")
		if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := run([]string{p}, "", 10); err == nil {
			t.Error("want an error")
		}
	})
	t.Run("no command", func(t *testing.T) {
		if _, err := run(nil, "", 10); err == nil {
			t.Error("want an error")
		}
	})
	t.Run("context ends", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
		defer cancel()
		_, err := ExecCommandRunner{}.RunCommand(ctx, Command{Argv: []string{script("c", "sleep 5")}, Dir: dir, MaxOutput: 10})
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("err = %v", err)
		}
	})
}
