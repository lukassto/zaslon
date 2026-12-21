package cli

import (
	"strings"
	"testing"
	"time"

	"github.com/lukassto/zaslon/internal/presence"
)

// graceHarness is a terminal session at a fixed time that the test moves. The
// binding says which terminal the process has, "" for none.
type graceWorld struct {
	*harness
	now     time.Time
	binding string
}

func newGraceWorld(t *testing.T) *graceWorld {
	t.Helper()
	w := &graceWorld{harness: releaseHarness(t), now: time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC), binding: "tty=ttys001;sid=10;uid=501;boot=b1"}
	w.env.Now = func() time.Time { return w.now }
	w.env.TTYBinding = func() string { return w.binding }
	return w
}

// graceFile is where the windows are kept.
func (w *graceWorld) graceFile() string {
	return shared{Env: w.env}.configRoot() + "/presence-grace.json"
}

func (w *graceWorld) release(t *testing.T, name string) {
	t.Helper()
	if code := w.run("allow", "--session", name); code != ExitOK {
		t.Fatalf("exit %d: %s %s", code, w.out, w.errb)
	}
}

func TestGraceSameTerminalWithinTheWindowAsksOnce(t *testing.T) {
	t.Parallel()
	w := newGraceWorld(t)
	w.release(t, "a")
	w.now = w.now.Add(4 * time.Minute)
	w.release(t, "b")
	if len(w.presenceAsked) != 1 {
		t.Fatalf("prompts = %d, want 1", len(w.presenceAsked))
	}
	w.mustContain("audit", readFile(t, w.auditPath()), `"reason":"granted.localauth.strong"`, `"reason":"granted.grace.tty"`)
}

func TestGraceExpires(t *testing.T) {
	t.Parallel()
	w := newGraceWorld(t)
	w.release(t, "a")
	w.now = w.now.Add(5*time.Minute + time.Second)
	w.release(t, "b")
	if len(w.presenceAsked) != 2 {
		t.Fatalf("prompts = %d, want 2", len(w.presenceAsked))
	}
}

func TestGraceIsNotExtendedByUse(t *testing.T) {
	t.Parallel()
	w := newGraceWorld(t)
	w.release(t, "a")
	for range 4 { // a use every minute for four minutes
		w.now = w.now.Add(time.Minute)
		w.release(t, "b")
	}
	w.now = w.now.Add(2 * time.Minute) // 6 minutes after the proof
	w.release(t, "c")
	if len(w.presenceAsked) != 2 {
		t.Fatalf("prompts = %d, want 2: use moved the end", len(w.presenceAsked))
	}
}

func TestGraceNeedsTheSameTerminal(t *testing.T) {
	t.Parallel()
	for _, other := range []string{"", "tty=ttys002;sid=10;uid=501;boot=b1", "tty=ttys001;sid=11;uid=501;boot=b1", "tty=ttys001;sid=10;uid=0;boot=b1", "tty=ttys001;sid=10;uid=501;boot=b2"} {
		w := newGraceWorld(t)
		w.release(t, "a")
		w.binding = other
		w.release(t, "b")
		if len(w.presenceAsked) != 2 {
			t.Errorf("binding %q: prompts = %d, want 2", other, len(w.presenceAsked))
		}
	}
}

func TestGraceNoTerminalNoWindow(t *testing.T) {
	t.Parallel()
	w := newGraceWorld(t)
	w.binding = "" // the Bash tool of an agent has no controlling terminal
	w.release(t, "a")
	w.release(t, "b")
	if len(w.presenceAsked) != 2 {
		t.Fatalf("prompts = %d, want 2", len(w.presenceAsked))
	}
	if _, ok := w.fs.files[w.graceFile()]; ok {
		t.Error("a record exists for a process without a terminal")
	}
}

func TestGraceSwitchedOffAndCappedByTheManagedFile(t *testing.T) {
	t.Parallel()
	w := newGraceWorld(t)
	w.setManaged("presence:\n  grace: 0s\n")
	w.release(t, "a")
	w.release(t, "b")
	if len(w.presenceAsked) != 2 {
		t.Errorf("window off: prompts = %d, want 2", len(w.presenceAsked))
	}

	w = newGraceWorld(t)
	w.setManaged("presence:\n  grace: 1m\n")
	w.release(t, "a")
	w.now = w.now.Add(30 * time.Second)
	w.release(t, "b")
	w.now = w.now.Add(time.Minute)
	w.release(t, "c")
	if len(w.presenceAsked) != 2 {
		t.Errorf("window 1m: prompts = %d, want 2", len(w.presenceAsked))
	}

	w = newGraceWorld(t)
	w.setManaged("presence:\n  grace: 2h\n") // above the embedded maximum
	w.release(t, "a")
	w.now = w.now.Add(16 * time.Minute)
	w.release(t, "b")
	if len(w.presenceAsked) != 2 {
		t.Errorf("window capped at 15m: prompts = %d, want 2", len(w.presenceAsked))
	}
}

func TestGraceNeverFromAWeakProof(t *testing.T) {
	t.Parallel()
	w := newGraceWorld(t)
	w.env.Presence = chainOf(terminalLink())
	w.release(t, "a")
	if _, ok := w.fs.files[w.graceFile()]; ok {
		t.Error("a yes on the terminal opened a window")
	}
}

func TestGraceDeniedPromptOpensNothing(t *testing.T) {
	t.Parallel()
	w := newGraceWorld(t)
	w.env.Presence = chainOf(strongLink(presence.Denied, nil))
	if code := w.run("allow", "--session", "a"); code == ExitOK {
		t.Fatal("a declined prompt passed")
	}
	if _, ok := w.fs.files[w.graceFile()]; ok {
		t.Error("a record exists after a no")
	}
}

// A client passes the token of its window through a descriptor. The token is
// held by the client, the record on disk holds only its hash.
func TestGraceTokenOfAnApprovalClient(t *testing.T) {
	t.Parallel()
	w := newGraceWorld(t)
	w.env.Platform.StdinKind = "null"
	w.env.Tty = nil
	held := "" // what the client keeps in memory
	w.env.GraceToken = func(fd int) (string, error) {
		if fd != 3 {
			t.Errorf("fd = %d", fd)
		}
		return held, nil
	}
	call := func(name string) string {
		t.Helper()
		if code := w.run("allow", "--session", name, "--ui-confirmed", "--grace-fd", "3"); code != ExitOK {
			t.Fatalf("exit %d: %s", code, w.out)
		}
		g, _ := w.doc()["grace"].(map[string]any)
		tok, _ := g["token"].(string)
		return tok
	}

	held = call("a")
	if held == "" || len(w.presenceAsked) != 1 {
		t.Fatalf("first call: token %q, prompts %d", held, len(w.presenceAsked))
	}
	raw := string(w.fs.files[w.graceFile()])
	if strings.Contains(raw, held) || !strings.Contains(raw, presence.TokenBind(held)) {
		t.Errorf("the record must hold the hash and not the token: %s", raw)
	}
	if tok := call("b"); tok != "" || len(w.presenceAsked) != 1 {
		t.Errorf("second call with the token: new token %q, prompts %d", tok, len(w.presenceAsked))
	}
	for _, f := range []string{readFile(t, w.auditPath()), string(w.fs.files[w.approvalsFile()])} {
		if strings.Contains(f, held) {
			t.Error("the token reached the audit log or the approvals")
		}
	}

	held = "not-the-token" // an agent that does not hold the token
	call("c")
	if len(w.presenceAsked) != 2 {
		t.Errorf("a wrong token: prompts = %d, want 2", len(w.presenceAsked))
	}

	held = call("d") // the wrong token asks again and returns a fresh one
	if len(w.presenceAsked) != 3 {
		t.Errorf("fresh token: prompts = %d, want 3", len(w.presenceAsked))
	}
	w.now = w.now.Add(6 * time.Minute)
	call("e")
	if len(w.presenceAsked) != 4 {
		t.Errorf("an expired token: prompts = %d, want 4", len(w.presenceAsked))
	}
}

func TestGraceFlagNeedsAClientCall(t *testing.T) {
	t.Parallel()
	w := newGraceWorld(t)
	for _, args := range [][]string{
		{"allow", "--session", "a", "--grace-fd", "3"},
		{"allow", "--session", "a", "--ui-confirmed", "--grace-fd", "-1"},
	} {
		if code := w.run(args...); code != ExitUsage {
			t.Errorf("%v: exit %d, want usage", args, code)
		}
	}
}

func TestGraceTokenWithoutClientDescriptorSupport(t *testing.T) {
	t.Parallel()
	w := newGraceWorld(t)
	w.env.Platform.StdinKind = "null"
	w.env.Tty = nil
	w.env.GraceToken = nil
	if code := w.run("allow", "--session", "a", "--ui-confirmed", "--grace-fd", "3"); code != ExitOK {
		t.Fatalf("exit %d: %s", code, w.out)
	}
	w.run("allow", "--session", "b", "--ui-confirmed", "--grace-fd", "3")
	if len(w.presenceAsked) != 2 {
		t.Errorf("prompts = %d, want 2", len(w.presenceAsked))
	}
}
