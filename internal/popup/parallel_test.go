//go:build !windows

package popup

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/lukassto/zaslon/internal/popup/present"
	"github.com/lukassto/zaslon/internal/popup/store"
	"github.com/lukassto/zaslon/internal/popup/window"
)

// barrierRunner holds every request inside Ask until n requests are waiting at
// the same time, like n windows that are open together. It never opens a window.
type barrierRunner struct {
	mu      sync.Mutex
	seen    []present.Request
	arrived sync.WaitGroup
	release chan struct{}
	result  func(present.Request) window.Result
}

func newBarrier(n int, result func(present.Request) window.Result) *barrierRunner {
	b := &barrierRunner{release: make(chan struct{}), result: result}
	b.arrived.Add(n)
	return b
}

func (b *barrierRunner) Ask(req present.Request, _ int) window.Result {
	b.mu.Lock()
	b.seen = append(b.seen, req)
	b.mu.Unlock()
	b.arrived.Done()
	<-b.release
	return b.result(req)
}

func permission(id, command string) string {
	in := `"tool_input":{"command":"` + command + `"}`
	if id != "" {
		in = `"tool_use_id":"` + id + `",` + in
	}
	return `{"hook_event_name":"PermissionRequest","session_id":"s-1","agent_id":"sub-1","cwd":"/work/proj","tool_name":"Bash",` + in + `}`
}

// hookWith runs the hook with its own stdin and stdout, for concurrent use.
func (r *rig) hookWith(raw string) (out string, code int) {
	env := r.env
	var stdout, stderr bytes.Buffer
	env.Stdin, env.Stdout, env.Stderr = strings.NewReader(raw), &stdout, &stderr
	app, err := New(env)
	if err != nil {
		r.t.Error(err)
		return "", 1
	}
	code = app.Run([]string{"hook"})
	return strings.TrimSpace(stdout.String()), code
}

func (r *rig) event(raw string) {
	r.t.Helper()
	env := r.env
	env.Stdin = strings.NewReader(raw)
	app, _ := New(env)
	if app.Run([]string{"event"}) != ExitOK {
		r.t.Fatal("event failed")
	}
}

func exists(path string) bool { _, err := os.Stat(path); return err == nil }

// The owner's session: a subagent asked twice, 10 s apart, both windows were open.
func TestParallelRequestsOfOneSessionStayApart(t *testing.T) {
	r := newRig(t)
	b := newBarrier(2, func(present.Request) window.Result { return answer("allow_once", 0) })
	r.env.Runner = b
	var wg sync.WaitGroup
	outs := make([]string, 2)
	for i, id := range []string{"toolu_A", "toolu_B"} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			outs[i], _ = r.hookWith(permission(id, "make "+id))
		}()
	}
	b.arrived.Wait() // both windows are open now
	a, c := b.seen[0], b.seen[1]
	if a.StackDX == c.StackDX || a.StackDY == c.StackDY || (a.StackDX != 0 && c.StackDX != 0) {
		t.Errorf("windows share a position: %v,%v and %v,%v", a.StackDX, a.StackDY, c.StackDX, c.StackDY)
	}
	if a.CallEventFile == "" || a.CallEventFile == c.CallEventFile {
		t.Errorf("the requests share a call event file: %q %q", a.CallEventFile, c.CallEventFile)
	}
	if a.EventFile == "" || a.EventFile != c.EventFile {
		t.Errorf("the session event file differs: %q %q", a.EventFile, c.EventFile)
	}
	if a.SlotFile == "" || c.SlotFile == "" || a.SlotFile == c.SlotFile || !exists(a.SlotFile) || !exists(c.SlotFile) {
		t.Errorf("slot files: %q %q", a.SlotFile, c.SlotFile)
	}
	close(b.release)
	wg.Wait()
	for i, out := range outs {
		if behaviorOf(t, out) != "allow" {
			t.Errorf("request %d got %q", i, out)
		}
	}
	if exists(a.SlotFile) || exists(c.SlotFile) {
		t.Error("an answered request kept its position")
	}
	if runs := store.ReadRuns(r.env.StateDir, 10); len(runs) != 2 || runs[0]["call"] == runs[1]["call"] || runs[0]["call"] == "" {
		t.Errorf("both runs must be in the history, apart: %v", runs)
	}
}

func behaviorOf(t *testing.T, out string) string {
	t.Helper()
	b, _ := behavior(t, out)
	return b
}

// A reminder keeps its position until its window ends: the hook returns, the window lives on.
func TestAReminderKeepsItsPositionUntilItsWindowEnds(t *testing.T) {
	r := newRig(t)
	r.runner.result = window.Result{Reason: window.ReasonTimeoutReminder}
	if out := r.hook("Bash", `{"command":"make a"}`); out != "" {
		t.Fatalf("a reminder answered %q", out)
	}
	slot := r.runner.calls[0].SlotFile
	if slot == "" || !exists(slot) {
		t.Fatalf("the reminder's position is gone: %q", slot)
	}
	r.runner.result = answer("allow_once", 0)
	r.hook("Bash", `{"command":"make b"}`)
	if next := r.runner.calls[1]; next.SlotFile == slot || next.StackDX == 0 {
		t.Errorf("the next window lies on the reminder: %+v", next)
	}
}

// What ends which reminder: the end of its own call, or the end of the turn. A
// call of a parallel request never does, and a new request writes nothing.
func TestOnlyTheOwnCallOrTheSessionEndsAReminder(t *testing.T) {
	r := newRig(t)
	r.hookWith(permission("toolu_A", "make a"))
	r.hookWith(permission("toolu_B", "make b"))
	reqA, reqB := r.runner.calls[0], r.runner.calls[1]
	if exists(reqA.EventFile) || exists(reqA.CallEventFile) || exists(reqB.EventFile) {
		t.Fatal("starting a request recorded an event: it would end the reminders of the others")
	}
	if reqA.EventSince == 0 || reqA.EventSince > reqB.EventSince {
		t.Errorf("since: %v %v", reqA.EventSince, reqB.EventSince)
	}
	r.event(`{"hook_event_name":"PostToolUse","session_id":"s-1","tool_use_id":"toolu_A","tool_name":"Bash","tool_input":{"command":"make a"}}`)
	if !exists(reqA.CallEventFile) || exists(reqB.CallEventFile) || exists(reqA.EventFile) {
		t.Errorf("a finished call must end its own reminder only (A %v, B %v, session %v)", exists(reqA.CallEventFile), exists(reqB.CallEventFile), exists(reqA.EventFile))
	}
	r.event(`{"hook_event_name":"PreToolUse","session_id":"s-1","tool_use_id":"toolu_C","tool_name":"Bash","tool_input":{"command":"ls"}}`)
	if exists(reqB.CallEventFile) || exists(reqB.EventFile) {
		t.Error("a call of another request ended this reminder")
	}
	r.event(`{"hook_event_name":"Stop","session_id":"s-1"}`)
	if !exists(reqB.EventFile) {
		t.Error("the end of the turn must end every reminder of the session")
	}
}

// Without a tool_use_id the PermissionRequest and the PostToolUse of the same
// call still meet: both hash session, tool and input.
func TestACallWithoutAnIDIsKeyedByItsInput(t *testing.T) {
	r := newRig(t)
	r.hookWith(permission("", "make a"))
	r.hookWith(permission("", "make b"))
	a, b := r.runner.calls[0], r.runner.calls[1]
	if a.CallEventFile == "" || a.CallEventFile == b.CallEventFile {
		t.Fatalf("keys: %q %q", a.CallEventFile, b.CallEventFile)
	}
	r.event(`{"hook_event_name":"PostToolUse","session_id":"s-1","tool_name":"Bash","tool_input":{"command":"make a"}}`)
	if !exists(a.CallEventFile) || exists(b.CallEventFile) {
		t.Error("the input hash did not match the call")
	}
}

func TestRunHistoryAnswersWhyACallWasNotAnswered(t *testing.T) {
	r := newRig(t)
	r.runner.result = window.Result{Reason: window.ReasonTimeoutReminder}
	r.hookWith(permission("toolu_A", "make a"))
	r.runner.result = answer("allow_once", 0)
	r.hookWith(permission("toolu_B", "make b"))
	runs := store.ReadRuns(r.env.StateDir, 5)
	if len(runs) != 2 || runs[0]["reason"] != "answered" || runs[1]["reason"] != "timeout_reminder" || runs[1]["behavior"] != "fallback" || runs[1]["subagent"] != true || runs[1]["tool"] != "Bash" {
		t.Fatalf("history: %v", runs)
	}
	raw, _ := os.ReadFile(filepath.Join(r.env.StateDir, store.HistoryFile))
	if strings.Contains(string(raw), "make a") || strings.Contains(string(raw), "toolu_A") {
		t.Errorf("the history holds request text: %s", raw)
	}
	app, _ := New(r.env)
	var out bytes.Buffer
	app.env.Stdout = &out
	app.Doctor(nil)
	if text := out.String(); !strings.Contains(text, "recent runs") || !strings.Contains(text, "timeout_reminder/fallback Bash") || !strings.Contains(text, "answered/allow Bash") {
		t.Errorf("doctor does not list the runs:\n%s", text)
	}
}

func TestStackOffsetMovesDownAndRight(t *testing.T) {
	for _, tc := range []struct {
		slot, step int
		dx, dy     float64
	}{{0, 24, 0, 0}, {1, 24, 24, 24}, {3, 24, 72, 72}, {-2, 24, 0, 0}} {
		if dx, dy := StackOffset(tc.slot, tc.step); dx != tc.dx || dy != tc.dy {
			t.Errorf("slot %d: %v %v", tc.slot, dx, dy)
		}
	}
}
