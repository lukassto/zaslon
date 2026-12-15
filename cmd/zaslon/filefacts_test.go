package main

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/lukassto/zaslon/internal/cli"
	"github.com/lukassto/zaslon/internal/config"
	"github.com/lukassto/zaslon/internal/policy"
	"github.com/lukassto/zaslon/internal/taint"
)

const factPolicy = `version: 1
file_facts:
  - name: window_deploy
    path: ~/.config/toolbox/window/deploy.json
    when:
      - scope == deploy
      - opened_at <= now < expires_at
      - expires_at - opened_at <= 14460
rules:
  - id: user.deploy-tool
    commands: [deploy-tool]
    flags_none: [--help]
    verdict: ask
    reason: "deploy-tool changes real infrastructure."
    context: {window_deploy: true}
    relax_to: allow
    examples:
      match: ["deploy-tool plan.json"]
      not_match: ["deploy-tool --help"]
`

// TestRealFactFilesOnDisk reads a window from a real file with the real
// reader: the open window relaxes, and every way the file can be wrong keeps
// the ask. Ownership is not tested here, the account running the test owns
// every file it makes.
func TestRealFactFilesOnDisk(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fact files are not supported on Windows")
	}
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	home := filepath.Join(root, "home")
	win := filepath.Join(home, ".config", "toolbox", "window", "deploy.json")
	write(t, filepath.Join(root, "rules.d", "10-facts.yml"), []byte(factPolicy))
	cfg, err := config.Defaults()
	if err != nil {
		t.Fatal(err)
	}
	in := cli.EngineInput{Config: cfg, Home: home, Lookup: policy.Lookup{Dirs: []string{filepath.Join(root, "rules.d")}}}
	j, err := newEngine(in)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().Unix()
	window := func(opened, expires int64) []byte {
		return []byte(fmt.Sprintf(`{"scope":"deploy","opened_at":%d,"expires_at":%d}`, opened, expires))
	}
	verdict := func(cmd, agent string) policy.Verdict {
		return j.Evaluate(policy.Call{Tool: "Bash", Command: cmd, Cwd: home, ProjectDir: home, Home: home, AgentID: agent}, taint.State{}).Verdict
	}
	reset := func() {
		for _, p := range []string{win, win + ".real"} {
			_ = os.Remove(p)
		}
	}
	tests := []struct {
		name  string
		setup func()
		want  policy.Verdict
	}{
		{"open window", func() { write(t, win, window(now-60, now+3600)) }, policy.Allow},
		{"no file", func() {}, policy.Ask},
		{"expired", func() { write(t, win, window(now-7200, now-3600)) }, policy.Ask},
		{"opened in the future (clock skew)", func() { write(t, win, window(now+600, now+3600)) }, policy.Ask},
		{"longer than the tool writes", func() { write(t, win, window(now-60, now+40000)) }, policy.Ask},
		{"malformed", func() { write(t, win, []byte(`{"scope":`)) }, policy.Ask},
		{"huge", func() { write(t, win, append(window(now-60, now+3600), []byte(strings.Repeat(" ", 1<<20))...)) }, policy.Ask},
		{"group writable", func() {
			write(t, win, window(now-60, now+3600))
			if err := os.Chmod(win, 0o660); err != nil {
				t.Fatal(err)
			}
		}, policy.Ask},
		{"world writable", func() {
			write(t, win, window(now-60, now+3600))
			if err := os.Chmod(win, 0o666); err != nil {
				t.Fatal(err)
			}
		}, policy.Ask},
		{"a symbolic link to a sound file", func() {
			write(t, win+".real", window(now-60, now+3600))
			if err := os.Symlink(win+".real", win); err != nil {
				t.Fatal(err)
			}
		}, policy.Ask},
		{"the directory of the file is a link", func() {
			real := filepath.Join(root, "elsewhere")
			write(t, filepath.Join(real, "deploy.json"), window(now-60, now+3600))
			if err := os.MkdirAll(filepath.Dir(filepath.Dir(win)), 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(real, filepath.Dir(win)); err != nil {
				t.Fatal(err)
			}
		}, policy.Ask},
		{"a directory further up is a link", func() {
			real := filepath.Join(root, "elsewhere", "window")
			write(t, filepath.Join(real, "deploy.json"), window(now-60, now+3600))
			if err := os.Symlink(filepath.Dir(real), filepath.Dir(filepath.Dir(win))); err != nil {
				t.Fatal(err)
			}
		}, policy.Ask},
		{"the directory is writable by its group", func() {
			write(t, win, window(now-60, now+3600))
			if err := os.Chmod(filepath.Dir(win), 0o770); err != nil {
				t.Fatal(err)
			}
		}, policy.Ask},
		{"a directory", func() {
			if err := os.MkdirAll(win, 0o700); err != nil {
				t.Fatal(err)
			}
		}, policy.Ask},
	}
	for _, tc := range tests {
		_ = os.RemoveAll(filepath.Dir(filepath.Dir(win))) // the directories, so no link of an earlier case survives
		_ = os.RemoveAll(filepath.Join(root, "elsewhere"))
		reset()
		tc.setup()
		if got := verdict("deploy-tool plan.json", ""); got != tc.want {
			t.Errorf("%s: %s, want %s", tc.name, got, tc.want)
		}
	}
	_ = os.RemoveAll(win)
	write(t, win, window(now-60, now+3600))
	if got := verdict("deploy-tool --help", ""); got != policy.Allow {
		t.Errorf("benign twin: %s", got)
	}
	if got := verdict("deploy-tool plan.json", "a1"); got != policy.Ask {
		t.Errorf("a subagent with an open window: %s", got)
	}
	// An agent write to the window file is denied.
	if d := j.Evaluate(policy.Call{Tool: "Write", Paths: []string{win}, Write: true, Cwd: home, ProjectDir: home, Home: home}, taint.State{}); d.Verdict != policy.Deny {
		t.Errorf("write to the window file: %s %s", d.Verdict, d.RuleID)
	}

	// The doctor reads the same file and says what it found.
	statuses, err := inspectFileFacts(in, home, home)
	if err != nil || len(statuses) != 1 || !statuses[0].Holds || statuses[0].Defect != "" || statuses[0].Path != win {
		t.Fatalf("statuses = %+v, %v", statuses, err)
	}
	if err := os.Chmod(win, 0o666); err != nil {
		t.Fatal(err)
	}
	if statuses, err = inspectFileFacts(in, home, home); err != nil || !strings.Contains(statuses[0].Defect, "writable") {
		t.Errorf("statuses = %+v, %v", statuses, err)
	}
}
