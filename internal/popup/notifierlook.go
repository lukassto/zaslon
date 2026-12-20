package popup

import (
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/lukassto/zaslon/internal/popup/text"
	"github.com/lukassto/zaslon/internal/steps"
)

// stepNotifier is the one step of `notifier install` and `notifier remove`.
const stepNotifier = "notifier"

type nowClock struct{ now func() time.Time }

func (c nowClock) Now() time.Time { return c.now() }

// notifierView prints the header of the command and starts its one step.
func (a *App) notifierView(command, dir string) (*steps.View, error) {
	look, err := steps.DefaultConfig()
	if err != nil {
		return nil, fmt.Errorf("step look: %w", err)
	}
	m := a.m
	step := steps.Step{ID: stepNotifier}
	var header string
	if command == "install" {
		step.Label, step.DoneLabel, step.Running = m.T("notifier_install_label"), m.T("notifier_install_done"), m.T("notifier_install_running")
		header = m.T("notifier_header_install", "version", a.env.Version)
	} else {
		step.Label, step.DoneLabel, step.Running = m.T("notifier_remove_label"), m.T("notifier_remove_done"), m.T("notifier_remove_running")
		header = m.T("notifier_header_remove", "version", a.env.Version)
	}
	sv := steps.New(a.env.Stdout, look, nowClock{a.env.Now}, a.env.Screen, steps.Options{Skipped: m.T("notifier_skipped")}, []steps.Step{step})
	for _, l := range sv.Header(header, text.Neutralise(a.home(dir))) {
		fmt.Fprintln(a.env.Stdout, l)
	}
	sv.Begin()
	return sv, nil
}

// tail is a line under the step with a catalogue text.
func (a *App) tail(sv *steps.View, key string) string { return sv.Tail(a.m.T(key), "") }

// home shows the home folder as ~.
func (a *App) home(path string) string {
	h := a.env.Home
	if h == "" {
		return path
	}
	if rest, ok := strings.CutPrefix(path, h+string(filepath.Separator)); ok {
		return "~" + string(filepath.Separator) + rest
	}
	return path
}
