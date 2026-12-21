package cli

import (
	"bytes"
	"context"
	"errors"
	"io"
	"path/filepath"
	"time"

	"github.com/lukassto/zaslon/internal/cmdsummary"
	"github.com/lukassto/zaslon/internal/popup"
	"github.com/lukassto/zaslon/internal/popup/present"
	"github.com/lukassto/zaslon/internal/secrets"
	"github.com/lukassto/zaslon/internal/settings"
	"github.com/lukassto/zaslon/internal/version"
)

// popupFolder is the name of the popup's state directory below the config root.
const popupFolder = "popup"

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
	state, osascript, afplay := popupOverrides(c.Getenv)
	if state == "" {
		state = filepath.Join(c.configRoot(), popupFolder)
	}
	return popup.Env{
		Getenv: c.Getenv, Now: c.Now, Home: c.Platform.Home, StateDir: state,
		Stdin: c.In, Stdout: c.Out, Stderr: c.Err, Binary: c.Platform.Binary, Version: version.Version, Screen: c.stepScreen(),
		Osascript: osascript, Afplay: afplay,
		Matcher: c.popupMatcher(ctx), Reviewer: c.popupReviewer(), HookTimeout: c.popupHookTimeout,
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

// popupReviewer summarises a long command with the same summary the hook puts
// into the host's own dialog, so the two never describe a command differently.
// The popup package may not import it, so it is brought in here. The header is
// built from the redacted command; the lines of the command are not touched.
func (c popupCmd) popupReviewer() present.Reviewer {
	summarizer := cmdsummary.New(func() []byte {
		// A table that cannot be read is left out: the review is only text.
		res, err := c.resolve(nil)
		if err != nil {
			return nil
		}
		w, _ := c.wrappers(res.Config)
		return w
	})
	return func(command string, aim int) (present.Reviewed, bool) {
		redacted, _ := secrets.Redact(command)
		rv, ok := summarizer.Review(command, redacted, aim)
		if !ok {
			return present.Reviewed{}, false
		}
		out := present.Reviewed{}
		for _, s := range rv.Segments {
			out.Segments = append(out.Segments, present.ReviewSegment{Text: s.Text, Strong: s.Weight == cmdsummary.Danger})
		}
		for _, m := range rv.Marks {
			mark := present.ReviewMark{Line: m.Line, Danger: m.Weight == cmdsummary.Danger}
			for _, sp := range m.Spans {
				mark.Spans = append(mark.Spans, [2]int{sp.Start, sp.End})
			}
			out.Marks = append(out.Marks, mark)
		}
		return out, true
	}
}

// popupHookTimeout reads the timeout of the registered popup hook from the Claude
// settings, so the popup never waits longer than the host lets its hook live.
func (c popupCmd) popupHookTimeout(projectDir string) (time.Duration, bool) {
	if c.SettingsFS == nil {
		return 0, false
	}
	st := settings.MustDefaults()
	if projectDir == "" {
		projectDir = c.projectDir()
	}
	return st.PopupTimeout(st.LoadSources(c.SettingsFS, c.Platform.Home, c.Getenv(envClaudeConfig), projectDir, st.ManagedDir(c.Platform.GOOS)))
}
