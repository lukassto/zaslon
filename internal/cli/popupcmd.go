package cli

import (
	"bytes"
	"context"
	"errors"
	"io"
	"path/filepath"

	"github.com/lukassto/zaslon/internal/popup"
)

// Environment variables of the popup. The home folder moves the popup's
// state, the other two replace the macOS tools, which is how the end to end
// tests run without a window or a sound.
const (
	envPopupHome      = "ZASLON_POPUP_HOME"
	envPopupOsascript = "ZASLON_POPUP_OSASCRIPT"
	envPopupAfplay    = "ZASLON_POPUP_AFPLAY"
	popupFolder       = "popup"
)

// popupCmd is `zaslon popup`: the macOS permission popup. It is a separate
// hook from `zaslon hook`, registered by the person (never by this program).
type popupCmd struct{ shared }

func (c popupCmd) Run(ctx context.Context, args []string) int {
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" || args[0] == "help" {
		c.print(c.Out, "cli.usage.popup")
		if len(args) == 0 {
			return ExitUsage
		}
		return ExitOK
	}
	app, err := popup.New(c.popupEnv(ctx))
	if err != nil {
		c.printf(c.Err, "cli.popup.failed", "reason", err.Error())
		return ExitFail
	}
	return app.Run(args)
}

func (c popupCmd) popupEnv(ctx context.Context) popup.Env {
	state := c.Getenv(envPopupHome)
	if state == "" {
		state = filepath.Join(c.configRoot(), popupFolder)
	}
	return popup.Env{
		Getenv: c.Getenv, Now: c.Now, Home: c.Platform.Home, StateDir: state,
		Stdin: c.In, Stdout: c.Out, Stderr: c.Err, Binary: c.Platform.Binary,
		Osascript: c.Getenv(envPopupOsascript), Afplay: c.Getenv(envPopupAfplay),
		Matcher: c.popupMatcher(ctx),
	}
}

// popupMatcher asks the guard in process, with the same document `zaslon
// learn --match --format json` prints, so the popup and the command cannot drift.
func (c popupCmd) popupMatcher(ctx context.Context) func([]byte) (int, []byte, error) {
	return func(hookJSON []byte) (int, []byte, error) {
		var out bytes.Buffer
		env := c.Env
		env.In, env.Out, env.Err = bytes.NewReader(hookJSON), &out, io.Discard
		code := learnCmd{shared: shared{Env: env}}.Run(ctx, []string{"--match", "--format", "json"})
		if code != ExitOK && out.Len() == 0 {
			return code, nil, errors.New("learn --match failed")
		}
		return code, out.Bytes(), nil
	}
}
