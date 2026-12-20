package steps

import (
	"io"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// Begin hides the cursor, draws the steps and starts the animation. It does
// nothing on a plain output.
func (v *View) Begin() {
	if !v.scr.Rich {
		return
	}
	_, _ = io.WriteString(v.w, v.cfg.Style.HideCursor)
	v.Start(v.clock.Now())
	v.stop = make(chan struct{})
	v.sig = make(chan os.Signal, 1)
	signal.Notify(v.sig, os.Interrupt, syscall.SIGTERM)
	v.wg.Add(2)
	go v.loop()
	go v.watchInterrupt()
}

// Start draws the first block at the time now without the animation loop. Begin
// uses it, and a test or a recorder can step the clock itself with Draw.
func (v *View) Start(now time.Time) {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.activeSince = now
	v.drawLocked(now)
}

func (v *View) loop() {
	defer v.wg.Done()
	t := time.NewTicker(v.cfg.Animation.Tick)
	defer t.Stop()
	for {
		select {
		case <-t.C:
			v.Draw(v.clock.Now())
		case <-v.stop:
			return
		}
	}
}

// watchInterrupt gives the cursor back before an interrupt ends the process,
// which would leave the terminal without one.
func (v *View) watchInterrupt() {
	defer v.wg.Done()
	select {
	case sig := <-v.sig:
		v.mu.Lock()
		_, _ = io.WriteString(v.w, v.cfg.Style.ShowCursor)
		v.mu.Unlock()
		signal.Stop(v.sig)
		if v.scr.Interrupted != nil {
			v.scr.Interrupted(sig)
			return
		}
		// With the handler gone, the signal has its default effect again.
		if p, err := os.FindProcess(os.Getpid()); err == nil {
			_ = p.Signal(sig)
		}
	case <-v.stop:
	}
}

// Draw redraws the block for the time now. The animation calls it on every tick.
func (v *View) Draw(now time.Time) {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.drawLocked(now)
}

// End stops the animation, lets the last transition finish, leaves the final
// state on the screen and shows the cursor again. Call it on every way out,
// for example with defer. A second call does nothing.
func (v *View) End() {
	v.mu.Lock()
	if !v.scr.Rich || v.ended {
		v.mu.Unlock()
		return
	}
	v.ended = true
	v.mu.Unlock()
	defer func() { _, _ = io.WriteString(v.w, v.cfg.Style.ShowCursor) }()
	if v.stop != nil {
		signal.Stop(v.sig)
		close(v.stop)
		v.wg.Wait()
	}
	v.mu.Lock()
	now := v.clock.Now()
	wait := v.remaining(now)
	v.mu.Unlock()
	if wait > 0 && v.scr.Sleep != nil {
		v.scr.Sleep(wait)
	}
	v.Draw(now.Add(wait))
}

// remaining is how long the longest running transition still takes.
func (v *View) remaining(now time.Time) time.Duration {
	var most time.Duration
	for _, s := range v.steps {
		if s.finished && s.status != Fail {
			if left := s.at.Add(v.cfg.Animation.Transition()).Sub(now); left > most {
				most = left
			}
		}
	}
	return most
}

// drawLocked replaces the block on the screen: it moves up over the lines
// drawn before and writes the new ones.
func (v *View) drawLocked(now time.Time) {
	lines := v.richLines(now)
	st := v.cfg.Style
	var b strings.Builder
	if v.drawn > 0 {
		b.WriteString(strings.Replace(st.CursorUp, "{n}", strconv.Itoa(v.drawn), 1))
	}
	for _, l := range lines {
		b.WriteString(st.ClearLine + l + "\n")
	}
	v.drawn = len(lines)
	_, _ = io.WriteString(v.w, b.String())
}
