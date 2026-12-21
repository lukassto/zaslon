//go:build !windows

package popup

import (
	"os"
	"sync"
	"testing"
	"time"

	"github.com/lukassto/zaslon/internal/popup/conf"
	"github.com/lukassto/zaslon/internal/popup/present"
	"github.com/lukassto/zaslon/internal/popup/store"
	"github.com/lukassto/zaslon/internal/popup/window"
)

// The hook writes its record before the window opens, so a run that never ends
// is visible as "pending" and the final record replaces it.
func TestARunIsRecordedBeforeItsWindowOpens(t *testing.T) {
	r := newRig(t)
	b := newBarrier(1, func(present.Request) window.Result { return answer("allow_once", 0) })
	r.env.Runner = b
	var wg sync.WaitGroup
	wg.Add(1)
	go func() { defer wg.Done(); r.hookWith(permission("toolu_P", "make p")) }()
	b.arrived.Wait()
	runs := store.ReadRuns(r.env.StateDir, 10)
	if len(runs) != 1 || runs[0]["reason"] != window.ReasonPending || runs[0]["call"] == "" || runs[0]["id"] == "" {
		t.Fatalf("record while the window is open: %v", runs)
	}
	close(b.release)
	wg.Wait()
	runs = store.ReadRuns(r.env.StateDir, 10)
	if len(runs) != 1 || runs[0]["reason"] != "answered" {
		t.Errorf("the final record must replace the pending one: %v", runs)
	}
}

// The host ends the hook (the person answered in the host first): the run is
// recorded as such, nothing is printed, and the hook exits at once.
func TestAHookTheHostEndsLeavesARecord(t *testing.T) {
	r := newRig(t)
	b := newBarrier(1, func(present.Request) window.Result { return answer("allow_once", 0) })
	r.env.Runner = b
	sig := make(chan os.Signal, 1)
	exited := make(chan int, 1)
	r.env.Signals, r.env.Exit = sig, func(code int) { exited <- code }
	var wg sync.WaitGroup
	wg.Add(1)
	go func() { defer wg.Done(); r.hookWith(permission("toolu_H", "make h")) }()
	b.arrived.Wait()
	sig <- os.Interrupt
	if code := <-exited; code != ExitOK {
		t.Errorf("exit code %d", code)
	}
	runs := store.ReadRuns(r.env.StateDir, 10)
	if len(runs) != 1 || runs[0]["reason"] != window.ReasonHostCancelled || runs[0]["tool"] != "Bash" {
		t.Errorf("record of an ended hook: %v", runs)
	}
	close(b.release)
	wg.Wait()
	if runs := store.ReadRuns(r.env.StateDir, 10); len(runs) != 1 || runs[0]["reason"] != window.ReasonHostCancelled {
		t.Errorf("the late end of the hook must not overwrite the record: %v", runs)
	}
}

// A request that a time permission answers has a record that says which request it was.
func TestAWindowAnsweredRequestNamesItsTool(t *testing.T) {
	r := newRig(t)
	r.runner.result = answer("allow_window", 60)
	r.hook("Bash", `{"command":"git push origin main"}`)
	r.hook("Bash", `{"command":"git push origin other"}`)
	run := r.lastRun()
	if run["reason"] != window.ReasonWindowAllowed || run["tool"] != "Bash" || run["call"] == "" || run["session"] == "" {
		t.Errorf("record: %v", run)
	}
}

// The registered hook runs 90 s and wait_seconds is 300: the window must turn into
// the reminder before the host ends the hook.
func TestTheWaitStaysBelowTheHookTimeoutOfTheHost(t *testing.T) {
	cases := []struct {
		name    string
		timeout time.Duration
		known   bool
		want    int
	}{
		{"owner's 90 s hook", 90 * time.Second, true, 80},
		{"generous hook", 330 * time.Second, true, 300},
		{"hook shorter than the margin", 5 * time.Second, true, 1},
		{"timeout unknown", 0, false, 300},
	}
	for _, tc := range cases {
		r := newRig(t)
		r.env.HookTimeout = func(string) (time.Duration, bool) { return tc.timeout, tc.known }
		var waited int
		r.env.Runner = waitRunner{&waited}
		r.hook("Bash", `{"command":"ls"}`)
		if waited != tc.want {
			t.Errorf("%s: window waited %d s, want %d", tc.name, waited, tc.want)
		}
	}
}

type waitRunner struct{ waited *int }

func (w waitRunner) Ask(_ present.Request, wait int) window.Result {
	*w.waited = wait
	return window.Result{Reason: window.ReasonTimeoutReminder}
}

func TestDoctorWarnsWhenTheHookIsEndedBeforeTheWaitIsOver(t *testing.T) {
	r := newRig(t)
	cfg, _ := conf.Load(nil)
	for timeout, ok := range map[time.Duration]bool{90 * time.Second: false, 315 * time.Second: true} {
		r.env.HookTimeout = func(string) (time.Duration, bool) { return timeout, true }
		app, _ := New(r.env)
		if c := app.checkHookTimeout(cfg); c.OK != ok {
			t.Errorf("timeout %v: %+v", timeout, c)
		}
	}
	r.env.HookTimeout = func(string) (time.Duration, bool) { return 0, false }
	app, _ := New(r.env)
	if c := app.checkHookTimeout(cfg); !c.OK {
		t.Errorf("unknown timeout must not fail: %+v", c)
	}
}
