package popup

import (
	"io"
	"time"

	"github.com/lukassto/zaslon/internal/popup/guard"
	"github.com/lukassto/zaslon/internal/popup/proc"
	"github.com/lukassto/zaslon/internal/popup/sound"
	"github.com/lukassto/zaslon/internal/popup/window"
)

// Env is everything the popup takes from the outside world.
type Env struct {
	Getenv func(string) string
	Now    func() time.Time
	// Home is the user's home folder, shortened to "~" in the window.
	Home string
	// StateDir holds the popup's private state.
	StateDir string
	Stdin    io.Reader
	Stdout   io.Writer
	Stderr   io.Writer
	// Binary is the zaslon binary the window runs for a click on the
	// suggestion row ("learn --apply" and the like).
	Binary string
	// Osascript and Afplay are the macOS tools; empty means the system ones.
	Osascript string
	Afplay    string
	// Matcher asks the guard for a suggestion in process; nil switches
	// learning suggestions off whatever the configuration says.
	Matcher guard.Matcher
	// Optional replacements, for tests: the window runner, the child
	// spawner, the sound player and the process runner.
	Runner  window.Runner
	Spawn   window.Spawner
	Player  sound.Player
	Process proc.Runner
}

func (e Env) osascript() string {
	if e.Osascript != "" {
		return e.Osascript
	}
	return proc.Osascript
}

func (e Env) afplay() string {
	if e.Afplay != "" {
		return e.Afplay
	}
	return proc.Afplay
}

func (e Env) clock() float64 { return float64(e.Now().UnixNano()) / 1e9 }

func (e Env) spawner() window.Spawner {
	if e.Spawn != nil {
		return e.Spawn
	}
	return window.Spawn
}

func (e Env) process() proc.Runner {
	if e.Process != nil {
		return e.Process
	}
	return proc.Run
}

func (e Env) player() sound.Player {
	if e.Player != nil {
		return e.Player
	}
	return sound.Afplay{Program: e.afplay(), Now: e.Now}
}
