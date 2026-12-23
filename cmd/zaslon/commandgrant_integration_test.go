package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestCommandGrantEndToEnd runs the real binary and the built-in packs: a
// command grant needs the owner's switch, lowers one ask of one project and
// stays an ask for a tainted session, another command, an agent session and a
// guard rule, and it is ignored again when the switch goes off.
func TestCommandGrantEndToEnd(t *testing.T) {
	s := newSandbox(t)
	if got := s.preUse(t, "clean", "tu-1", forceCmd); got != "ask" {
		t.Fatalf("before the grant: %q, want ask", got)
	}
	if _, stderr, code := s.runConfirmed(t, nil, "grant", "add", "--command", forceCmd, "--for", "1h"); code == 0 || !strings.Contains(stderr, "grant.commands_enabled") {
		t.Fatalf("a grant was created with the switch off (%d): %s", code, stderr)
	}
	setSwitch := func(on string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(s.configFile()), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(s.configFile(), []byte("grant:\n  commands_enabled: "+on+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	setSwitch("true")
	if _, stderr, code := s.runWith(t, []string{"CLAUDECODE=1"}, "grant", "add", "--command", forceCmd); code == 0 {
		t.Fatalf("an agent session created a command grant: %s", stderr)
	}
	if _, stderr, code := s.run(t, "y\n", "grant", "add", "--command", forceCmd); code == 0 {
		t.Fatalf("stdin answered the question: %s", stderr)
	}
	if got := s.preUse(t, "clean", "tu-2", forceCmd); got != "ask" {
		t.Fatalf("a refused grant changed the verdict: %q", got)
	}
	if out, stderr, code := s.runConfirmed(t, nil, "grant", "add", "--command", forceCmd, "--for", "1h"); code != 0 {
		t.Fatalf("grant add: %d %s %s", code, out, stderr)
	}
	if got := s.preUse(t, "clean", "tu-3", forceCmd); got != "" {
		t.Errorf("the granted command: %q, want a silent allow", got)
	}
	if got := s.preUse(t, "clean", "tu-4", "git reset --hard HEAD~2"); got != "ask" {
		t.Errorf("another command was granted: %q", got)
	}
	s.postWebFetch(t, "tainted")
	if got, _ := s.verdict(t, "tainted", forceCmd); got == "" {
		t.Errorf("a tainted session was granted")
	}
	if out, _, code := s.runConfirmed(t, nil, "grant", "add", "--command", "zaslon uninstall"); code == 0 {
		t.Errorf("a guard rule was granted: %s", out)
	}
	logData, err := os.ReadFile(filepath.Join(s.stateDir(), "audit.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(logData), `"reason":"used:`) {
		t.Error("the use of the grant is not audited")
	}
	list, _, _ := s.run(t, "", "grant", "list")
	if !strings.Contains(list, "command") || !strings.Contains(list, "exact command: "+forceCmd) {
		t.Errorf("list = %q", list)
	}
	setSwitch("false")
	if got := s.preUse(t, "clean", "tu-5", forceCmd); got != "ask" {
		t.Errorf("a grant was used with the switch off: %q", got)
	}
}
