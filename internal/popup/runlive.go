package popup

import (
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/lukassto/zaslon/internal/popup/store"
	"github.com/lukassto/zaslon/internal/popup/window"
)

// begin writes the record of a run before its window opens. A hook the host
// kills without a signal (SIGKILL) then still leaves a "pending" run behind,
// and the final record replaces it.
func (a *App) begin(meta RunMeta) {
	a.mu.Lock()
	a.live = &liveRun{meta: meta, started: a.env.Now()}
	a.mu.Unlock()
	run := store.Run{ID: a.runID, Reason: window.ReasonPending, Behavior: string(Fallback), Call: meta.Call, Session: meta.Session, Tool: meta.Tool, Subagent: meta.Subagent, Slot: meta.Slot}
	if err := store.WriteRun(a.env.StateDir, a.env.clock(), run, a.keepRuns()); err != nil {
		a.warn(a.m.T("warn_log_failed", "log", store.LogFile, "reason", "state error"))
	}
}

// finish marks the hook as ending by itself. It is false when the signal
// handler already took over, which wrote the record.
func (a *App) finish() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.closed {
		return false
	}
	a.closed = true
	return true
}

// watchSignals records a hook that the host ends (the person answered in the
// host first, or the host's own timeout) and exits quietly. The window runs in its
// own session and goes on: it closes itself when the call ran, or becomes the reminder.
// The returned function stops watching.
func (a *App) watchSignals() func() {
	ch, stop := a.env.Signals, func() {}
	if ch == nil {
		caught := make(chan os.Signal, 1)
		signal.Notify(caught, syscall.SIGTERM, syscall.SIGINT, syscall.SIGHUP)
		ch, stop = caught, func() { signal.Stop(caught) }
	}
	done := make(chan struct{})
	go func() {
		select {
		case <-ch:
			a.hostEnded()
		case <-done:
		}
	}()
	return func() { close(done); stop() }
}

func (a *App) hostEnded() {
	if !a.finish() {
		return
	}
	a.mu.Lock()
	live := a.live
	a.mu.Unlock()
	run := store.Run{ID: a.runID, Reason: window.ReasonHostCancelled, Behavior: string(Fallback)}
	if live != nil {
		m := live.meta
		run.Call, run.Session, run.Tool, run.Subagent, run.Slot = m.Call, m.Session, m.Tool, m.Subagent, m.Slot
		run.ElapsedMS = max(0, int(a.env.Now().Sub(live.started)/time.Millisecond))
	}
	_ = store.WriteRun(a.env.StateDir, a.env.clock(), run, a.keepRuns())
	if a.env.Exit != nil {
		a.env.Exit(ExitOK)
		return
	}
	// Hand the signal back to the system, which ends the process as it would have.
	signal.Reset(syscall.SIGTERM, syscall.SIGINT, syscall.SIGHUP)
	_ = syscall.Kill(os.Getpid(), syscall.SIGTERM)
}
