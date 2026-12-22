package window

import (
	"encoding/json"
	"strconv"
	"time"

	"github.com/lukassto/zaslon/internal/popup/present"
	"github.com/lukassto/zaslon/internal/popup/proc"
	"github.com/lukassto/zaslon/internal/popup/sound"
)

// Reasons a run ended the way it did. They are written to last-run.json.
const (
	ReasonAnswered        = "answered"
	ReasonTimeout         = "timeout"
	ReasonTimeoutReminder = "timeout_reminder"
	ReasonCancelled       = "cancelled"
	ReasonDialogError     = "dialog_error"
	ReasonStartTimeout    = "start_timeout"
	// ReasonPending marks a run whose window is open; ReasonHostCancelled one whose hook
	// the host ended (the person answered in the host, or its own timeout).
	ReasonPending       = "pending"
	ReasonHostCancelled = "host_cancelled"
	ReasonParseError    = "parse_error"
	ReasonWindowAllowed = "window_allowed"
	ReasonError         = "error"
)

const finishSeconds = 5

// Answer is what the person chose.
type Answer struct {
	Kind    string
	Minutes *int
}

// Result is what happened when a request was shown: the answer, or why there is none.
type Result struct {
	Answer      *Answer
	Reason      string
	ButtonIndex *int
	ExitCode    *int
	Stderr      string
	Window      map[string]any
	Sound       *sound.Report
	Learn       map[string]any
}

// Runner shows a request. The result has no answer on timeout, cancel or any failure.
type Runner interface {
	Ask(req present.Request, waitSeconds int) Result
}

// Osascript shows the request in the native window built by the window script.
type Osascript struct {
	Spawn     Spawner
	Style     Style
	StateDir  string
	Program   string
	Sound     func() sound.Plan
	Player    sound.Player
	SoundTool string
	Process   proc.Runner
	DryRun    bool
}

// Ask implements [Runner].
func (o Osascript) Ask(req present.Request, waitSeconds int) Result {
	payload, err := BuildPayload(req, o.Style, waitSeconds, o.DryRun)
	if err != nil {
		return Result{Reason: ReasonError}
	}
	payloadJSON, err := json.Marshal(payload)
	if err != nil {
		return Result{Reason: ReasonError}
	}
	script, err := ScriptPath(o.StateDir)
	if err != nil {
		return Result{Reason: ReasonDialogError, Stderr: "script"}
	}
	child, err := o.Spawn([]string{o.Program, "-l", "JavaScript", script, string(payloadJSON)})
	if err != nil {
		return Result{Reason: ReasonDialogError, Stderr: "spawn"}
	}
	// The sound starts with the window, in its own process (not in the script).
	handle, report := sound.Start(o.Sound(), o.Player, o.SoundTool)
	// Both clocks stop while the Mac sleeps (Go timers on macOS use the awake time, like the window
	// script's uptime clock), so the hook and the window give up at the same moment.
	total := time.Duration(waitSeconds+o.Style.FirstLineGrace) * time.Second
	line, timedOut := child.FirstLine(o.startWait(total))
	started := !timedOut && line == StartedMarker
	if started {
		line, timedOut = child.FirstLine(total)
	}
	var res Result
	switch {
	case timedOut && !started && o.Style.StartWait > 0:
		// The window never came up: ask the host now, not after the whole wait.
		child.Kill()
		res = Result{Reason: ReasonStartTimeout}
	case timedOut:
		child.Kill()
		res = Result{Reason: ReasonTimeout}
	case line == TimeoutMarker:
		// The window lives on as the reminder, or (reminder off) closes itself. The hook
		// does not wait for it either way.
		zero := 0
		res = Result{Reason: ReasonTimeout, ExitCode: &zero}
		if req.Reminder {
			res.Reason = ReasonTimeoutReminder
		}
	default:
		res = finished(req, line, child)
	}
	inside, rest := SplitProbes(child.StderrText())
	events, rest := SplitLearn(rest)
	sound.Finish(report, handle, 0)
	sound.ReadSystemVolume(report, o.Process, o.Program, time.Duration(5)*time.Second)
	res.Stderr = CleanStderr(rest, req, string(payloadJSON), o.Style.StderrChars)
	res.Window = map[string]any{"inside": inside, "outside": nil}
	res.Sound = report
	if len(events) > 0 {
		res.Learn = map[string]any{"events": events}
	}
	return res
}

// startWait is how long the hook waits for the started line: the configured
// time, or the whole wait when none is set.
func (o Osascript) startWait(total time.Duration) time.Duration {
	if o.Style.StartWait > 0 {
		return time.Duration(o.Style.StartWait) * time.Second
	}
	return total
}

// finished turns the first line of a script that is ending into a result.
func finished(req present.Request, line string, child Child) Result {
	code, ended := child.Finish(finishSeconds * time.Second)
	if !ended || code != 0 {
		return Result{Reason: ReasonDialogError, ExitCode: ptrIf(ended, code)}
	}
	zero := 0
	if line == CancelOutput {
		return Result{Reason: ReasonCancelled, ExitCode: &zero}
	}
	index, err := strconv.Atoi(line)
	if err != nil || index < 0 || index >= len(req.Buttons) {
		return Result{Reason: ReasonDialogError, ExitCode: &zero}
	}
	b := req.Buttons[index]
	return Result{Answer: &Answer{Kind: b.Kind, Minutes: b.Minutes}, Reason: ReasonAnswered, ButtonIndex: &index, ExitCode: &zero}
}

func ptrIf(ok bool, v int) *int {
	if !ok {
		return nil
	}
	return &v
}

// Notify shows a quiet, non-interactive notification.
func Notify(run proc.Runner, program, title, body string) {
	args := []string{program, "-e", "on run argv", "-e", "display notification (item 1 of argv) with title (item 2 of argv)", "-e", "end run", "--", body, title}
	_, _ = run(args, 10*time.Second)
}
