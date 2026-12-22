package popup

import (
	"io"
	"os"
	"time"

	"github.com/lukassto/zaslon/internal/popup/guard"
	"github.com/lukassto/zaslon/internal/popup/notifier"
	"github.com/lukassto/zaslon/internal/popup/present"
	"github.com/lukassto/zaslon/internal/popup/proc"
	"github.com/lukassto/zaslon/internal/popup/sound"
	"github.com/lukassto/zaslon/internal/popup/window"
	"github.com/lukassto/zaslon/internal/steps"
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
	// Version is the version of zaslon, shown in the header of a setup command.
	Version string
	// Screen says whether the output is a colour terminal, for the step lines
	// of `notifier install` and `notifier remove`. The zero value is plain output.
	Screen steps.Screen
	// Binary is the zaslon binary the window runs for a click on the
	// suggestion row ("learn --apply" and the like).
	Binary string
	// Osascript and Afplay are the macOS tools; empty means the system ones.
	Osascript string
	Afplay    string
	// NotifierDir is the notification helper bundle; empty means ~/Applications/Zaslon.app.
	NotifierDir string
	// Matcher asks the guard for a suggestion in process; nil switches
	// learning suggestions off whatever the configuration says.
	Matcher guard.Matcher
	// Reviewer summarises a long Bash command for the review box; nil shows
	// every command as a plain box.
	Reviewer present.Reviewer
	// Optional replacements, for tests: the window runner, the child
	// spawner, the sound player and the process runner.
	Runner  window.Runner
	Spawn   window.Spawner
	Player  sound.Player
	Process proc.Runner
	// Executable says whether a path is an existing executable file; nil means
	// the real file system. Used to find the programs a host action needs.
	Executable func(string) bool
	// Dir says whether a path is an existing folder; nil means the real file system.
	Dir func(string) bool
	// Signals delivers the signals that end the hook (the host stopping it); nil means the
	// real SIGTERM, SIGINT and SIGHUP. Exit replaces ending the process after such a signal (tests).
	// HookTimeout returns the timeout of the registered popup hook for a project
	// folder; ok is false when it is unknown. Nil means unknown.
	HookTimeout func(projectDir string) (time.Duration, bool)
	Signals     <-chan os.Signal
	Exit        func(int)
}

func (e Env) isDir() func(string) bool {
	if e.Dir != nil {
		return e.Dir
	}
	return func(path string) bool { info, err := os.Stat(path); return err == nil && info.IsDir() }
}

func (e Env) executable() func(string) bool {
	if e.Executable != nil {
		return e.Executable
	}
	return isExecutable
}

func isExecutable(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular() && info.Mode().Perm()&0o111 != 0
}

func (e Env) osascript() string {
	if e.Osascript != "" {
		return e.Osascript
	}
	return proc.Osascript
}

// notifierDir is the helper bundle, or "" when there is no home to look in.
func (e Env) notifierDir() string {
	switch {
	case e.NotifierDir != "":
		return e.NotifierDir
	case e.Home != "":
		return notifier.DefaultDir(e.Home)
	}
	return ""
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
