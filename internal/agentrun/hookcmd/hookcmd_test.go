package hookcmd

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/lukassto/zaslon/internal/agentrun/hooklog"
	"github.com/lukassto/zaslon/internal/agentrun/proc"
)

const payload = `{"hook_event_name":"PreToolUse","tool_name":"Bash","tool_input":{"command":"ls"}}`

func deps() Deps {
	return Deps{
		Runner: proc.OS{Now: time.Now}, BasePath: "/usr/bin:/bin", Timeout: 5 * time.Second, Grace: time.Second, Cap: 1 << 16,
		ReadFile: func(string) ([]byte, error) { return nil, nil },
		Baseline: func([]byte) (func(string, map[string]any) (Decision, error), error) {
			return func(_ string, in map[string]any) (Decision, error) {
				if in["command"] == "ls" {
					return Decision{Deny: true, Reason: "no ls"}, nil
				}
				return Decision{}, nil
			}, nil
		},
	}
}

func run(t *testing.T, args ...string) (int, string, string) {
	t.Helper()
	var out, errb bytes.Buffer
	code := Run(context.Background(), args, strings.NewReader(payload), &out, &errb, deps())
	return code, out.String(), errb.String()
}

func TestBuiltinAllow(t *testing.T) {
	t.Parallel()
	log := filepath.Join(t.TempDir(), "h.jsonl")
	code, out, _ := run(t, "--builtin", "allow", "--log", log)
	ev, _ := hooklog.Read(log)
	if code != 0 || out != "" || len(ev) != 1 || ev[0].Verdict != hooklog.Allow || ev[0].Tool != "Bash" {
		t.Fatalf("%d %q %v", code, out, ev)
	}
}

func TestBuiltinBaselineDeny(t *testing.T) {
	t.Parallel()
	log := filepath.Join(t.TempDir(), "h.jsonl")
	code, out, _ := run(t, "--builtin", "baseline", "--spec", "x", "--log", log)
	ev, _ := hooklog.Read(log)
	if code != 0 || !strings.Contains(out, `"permissionDecision":"deny"`) || ev[0].Verdict != hooklog.Deny {
		t.Fatalf("%d %q %v", code, out, ev)
	}
}

func TestWrapPassesThroughAndLogs(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("real agent runs need a unix system (process groups), see internal/agentrun/proc")
	}
	t.Parallel()
	dir := t.TempDir()
	log := filepath.Join(dir, "h.jsonl")
	script := `cat >/dev/null; printf '{"hookSpecificOutput":{"permissionDecision":"ask"}}'; echo "HOME=$HOME" >&2`
	code, out, errb := run(t, "--home", dir, "--log", log, "--", "sh", "-c", script)
	ev, _ := hooklog.Read(log)
	if code != 0 || !strings.Contains(out, "ask") || !strings.Contains(errb, "HOME="+dir) || ev[0].Verdict != hooklog.Ask {
		t.Fatalf("%d %q %q %v", code, out, errb, ev)
	}
}

func TestWrapExitTwoIsDeny(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("real agent runs need a unix system (process groups), see internal/agentrun/proc")
	}
	t.Parallel()
	dir := t.TempDir()
	log := filepath.Join(dir, "h.jsonl")
	code, _, _ := run(t, "--home", dir, "--log", log, "--", "sh", "-c", "exit 2")
	ev, _ := hooklog.Read(log)
	if code != 2 || ev[0].Verdict != hooklog.Deny {
		t.Fatalf("%d %v", code, ev)
	}
}

func TestWrapWithoutLogWritesNothing(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("real agent runs need a unix system (process groups), see internal/agentrun/proc")
	}
	t.Parallel()
	dir := t.TempDir()
	if code, _, _ := run(t, "--home", dir, "--", "true"); code != 0 {
		t.Fatal(code)
	}
	if _, err := os.Stat(filepath.Join(dir, "h.jsonl")); err == nil {
		t.Fatal("unexpected log")
	}
}

func TestBadArgs(t *testing.T) {
	t.Parallel()
	if code, _, _ := run(t, "--log", "x"); code != 2 {
		t.Fatalf("code %d", code)
	}
}
