package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const forceCmd = "git reset --hard HEAD~1"

func (s sandbox) preUse(t *testing.T, session, toolUse, command string) string {
	t.Helper()
	doc := s.hookDoc("PreToolUse", session, "Bash", `{"command":`+quote(command)+`}`, `,"tool_use_id":`+quote(toolUse))
	stdout, stderr, code := s.run(t, doc, "hook", "pre")
	if code != 0 {
		t.Fatalf("pre: exit %d: %s", code, stderr)
	}
	if stdout == "" {
		return ""
	}
	return decision(t, stdout)
}

func (s sandbox) postUse(t *testing.T, session, toolUse, command string) {
	t.Helper()
	doc := s.hookDoc("PostToolUse", session, "Bash", `{"command":`+quote(command)+`}`,
		`,"tool_use_id":`+quote(toolUse)+`,"tool_response":{"stdout":"ok","stderr":"","interrupted":false,"isImage":false}`)
	if _, stderr, code := s.run(t, doc, "hook", "post"); code != 0 {
		t.Fatalf("post: exit %d: %s", code, stderr)
	}
}

// TestApprovalEndToEnd runs the real binary and the built-in packs: an ask
// becomes an allow after a confirmed approval, and stays an ask for a tainted
// session, a guard rule and an agent session.
func TestApprovalEndToEnd(t *testing.T) {
	s := newSandbox(t)
	if got := s.preUse(t, "clean", "tu-1", forceCmd); got != "ask" {
		t.Fatalf("before the approval: %q, want ask", got)
	}
	if _, stderr, code := s.runWith(t, []string{"CLAUDECODE=1"}, "allow", "--command", forceCmd); code == 0 {
		t.Fatalf("an agent session created an approval: %s", stderr)
	}
	if _, stderr, code := s.run(t, "y\n", "allow", "--command", forceCmd); code == 0 {
		t.Fatalf("stdin answered the question: %s", stderr)
	}
	if got := s.preUse(t, "clean", "tu-2", forceCmd); got != "ask" {
		t.Fatalf("a refused approval changed the verdict: %q", got)
	}
	if out, stderr, code := s.runConfirmed(t, nil, "allow", "--command", forceCmd); code != 0 {
		t.Fatalf("allow: %d %s %s", code, out, stderr)
	}
	if got := s.preUse(t, "clean", "tu-3", "git reset --hard HEAD~3"); got != "" {
		t.Errorf("approved shape: %q, want a silent allow", got)
	}
	if got := s.preUse(t, "clean", "tu-4", "git reset --hard origin/main"); got == "" {
		t.Errorf("another shape was approved")
	}
	s.postWebFetch(t, "tainted")
	if got, _ := s.verdict(t, "tainted", forceCmd); got == "" {
		t.Errorf("a tainted session was approved")
	}
	if out, _, code := s.runConfirmed(t, nil, "allow", "--command", "zaslon uninstall"); code == 0 {
		t.Errorf("a guard rule was approved: %s", out)
	}
	logData, err := os.ReadFile(filepath.Join(s.stateDir(), "audit.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(logData), `"approval":"`) {
		t.Error("the approved call is not audited with its approval id")
	}
	list, _, _ := s.run(t, "", "allow", "list")
	if !strings.Contains(list, "Bash git reset --hard <arg>") || strings.Contains(list, "HEAD~3") {
		t.Errorf("list = %q", list)
	}
}

// TestLearnEndToEnd checks the poisoning case with the real binary: an ask
// repeated many times on one day is held back and nothing can be applied.
func TestLearnEndToEnd(t *testing.T) {
	s := newSandbox(t)
	for i := 0; i < 6; i++ {
		id := "tu-" + string(rune('a'+i))
		if got := s.preUse(t, "agent", id, forceCmd); got != "ask" {
			t.Fatalf("ask %d: %q", i, got)
		}
		s.postUse(t, "agent", id, forceCmd)
	}
	out, stderr, code := s.run(t, "", "learn", "--suggest")
	if code != 0 {
		t.Fatalf("learn: %d %s", code, stderr)
	}
	if !strings.Contains(out, "no suggestions") || !strings.Contains(out, "held back") || strings.Contains(out, "--apply") {
		t.Errorf("learn output:\n%s", out)
	}
	if _, stderr, code := s.run(t, "", "learn", "--apply", "deadbeef"); code == 0 {
		t.Errorf("apply without a suggestion or a terminal succeeded: %s", stderr)
	}
	if list, _, _ := s.run(t, "", "allow", "list"); !strings.Contains(list, "no active approvals") {
		t.Errorf("learn created an approval: %q", list)
	}
}

func TestImproveEndToEnd(t *testing.T) {
	s := newSandbox(t)
	out, stderr, code := s.run(t, "", "improve", "--dry-run", "--missed", "mytool frobnicate "+s.project+"/build --everything")
	if code != 0 {
		t.Fatalf("improve: %d %s", code, stderr)
	}
	if strings.Contains(out, s.project) || !strings.Contains(out, "Nothing has been sent") || !strings.Contains(out, "issues/new?") {
		t.Errorf("improve output:\n%s", out)
	}
}
