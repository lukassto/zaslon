package steps

import (
	"io"
	"os"
	"sync"
	"time"
	"unicode/utf8"
)

// Clock tells the time.
type Clock interface {
	Now() time.Time
}

// Screen is what the output is. The composition root fills it from the
// terminal.
type Screen struct {
	// Rich is true on a colour terminal: symbols, colour and lines that are
	// redrawn in place. Everywhere else the output is plain lines.
	Rich bool
	// Sleep waits at the end so that the last step can finish its transition.
	// Nil means no waiting.
	Sleep func(time.Duration)
	// Interrupted is called after an interrupt (Ctrl-C, SIGTERM) arrived while
	// the steps ran, once the cursor is back. Nil means the signal is sent to
	// the process again with its default action, which ends it.
	Interrupted func(os.Signal)
}

// Step is one line of the list. The texts are finished wording.
type Step struct {
	ID string
	// Label names the step while it waits and while it runs, DoneLabel when it
	// ended well. An empty DoneLabel means Label.
	Label, DoneLabel string
	// Running is the text beside the running step.
	Running string
}

// Options is the wording the view needs besides the steps.
type Options struct {
	// Skipped is the text of a step that never ran because an earlier one failed.
	Skipped string
}

// Status is how a step ended.
type Status int

// A step that passed, one that passed with a note, and one that failed.
const (
	OK Status = iota
	Warn
	Fail
)

type state struct {
	spec     Step
	finished bool
	status   Status
	detail   string
	at       time.Time
}

// View shows the steps of one run. On a plain output it writes one line when a
// step ends. On a rich terminal it lists all steps at once, lets the running
// one spin, and redraws the block in place. The animation runs on the clock
// only, it never delays the work.
type View struct {
	w     io.Writer
	cfg   Config
	clock Clock
	scr   Screen
	opts  Options

	mu          sync.Mutex
	steps       []state
	running     string
	activeSince time.Time
	drawn       int
	ended       bool
	stop        chan struct{}
	sig         chan os.Signal
	wg          sync.WaitGroup
}

// New builds a view of the steps. Nothing is written until Begin or a step ends.
func New(w io.Writer, cfg Config, clock Clock, scr Screen, opts Options, list []Step) *View {
	v := &View{w: w, cfg: cfg, clock: clock, scr: scr, opts: opts}
	for _, s := range list {
		// The label column fits the longest label of this list plus one space,
		// so every detail lines up and has a space before it.
		v.cfg.LabelWidth = max(v.cfg.LabelWidth, utf8.RuneCountInString(s.Label)+1, utf8.RuneCountInString(s.DoneLabel)+1)
		v.steps = append(v.steps, state{spec: s})
	}
	return v
}

// SetDetail replaces the text beside the running step, for example a progress
// bar. An empty text brings back the Running text of the step.
func (v *View) SetDetail(text string) {
	v.mu.Lock()
	v.running = text
	v.mu.Unlock()
}

// Finish ends the step with the id. The next step becomes the running one at
// once. detail is the text beside the label.
func (v *View) Finish(id string, st Status, detail string) {
	v.mu.Lock()
	defer v.mu.Unlock()
	for i := range v.steps {
		if v.steps[i].spec.ID == id && !v.steps[i].finished {
			v.finishLocked(i, st, detail)
			return
		}
	}
}

// Active is the id of the running step, empty when all ended.
func (v *View) Active() string {
	v.mu.Lock()
	defer v.mu.Unlock()
	if i := v.active(); i >= 0 {
		return v.steps[i].spec.ID
	}
	return ""
}

// Fail ends the running step as failed. The steps after it never ran, they are
// shown as skipped.
func (v *View) Fail(detail string) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if i := v.active(); i >= 0 {
		v.finishLocked(i, Fail, detail)
	}
}

func (v *View) finishLocked(i int, st Status, detail string) {
	now := v.clock.Now()
	v.steps[i].finished, v.steps[i].status, v.steps[i].detail, v.steps[i].at = true, st, detail, now
	v.activeSince, v.running = now, ""
	if v.scr.Rich {
		v.drawLocked(now)
		return
	}
	_, _ = io.WriteString(v.w, v.plainLine(v.steps[i])+"\n")
}

// active is the first step that has not ended, -1 when all ended or one failed.
func (v *View) active() int {
	if v.failed() {
		return -1
	}
	for i, s := range v.steps {
		if !s.finished {
			return i
		}
	}
	return -1
}

func (v *View) failed() bool {
	for _, s := range v.steps {
		if s.finished && s.status == Fail {
			return true
		}
	}
	return false
}
