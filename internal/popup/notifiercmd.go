package popup

import (
	"fmt"
	"os"

	"github.com/lukassto/zaslon/internal/popup/notifier"
	"github.com/lukassto/zaslon/internal/popup/text"
	"github.com/lukassto/zaslon/internal/popup/window"
	"github.com/lukassto/zaslon/internal/steps"
)

// notifyFunc posts a side notification: through the helper app when it is
// installed (the banner then carries the Zaslon icon), otherwise, or when the
// helper fails, through osascript. A broken helper never costs a notification.
func (a *App) notifyFunc() func(string) {
	e, title := a.env, a.m.T("notify_title")
	return func(body string) {
		if dir := e.notifierDir(); dir != "" && notifier.Show(e.process(), dir, title, body) == nil {
			return
		}
		window.Notify(e.process(), e.osascript(), title, body)
	}
}

// Notifier runs `notifier install` and `notifier remove`. Both only touch the
// helper bundle, and only when the person types them.
func (a *App) Notifier(args []string) int {
	dir := a.env.notifierDir()
	if len(args) != 1 || dir == "" || args[0] != "install" && args[0] != "remove" {
		fmt.Fprintln(a.env.Stderr, a.m.T("cli_usage"))
		return ExitUsage
	}
	sv, err := a.notifierView(args[0], dir)
	if err != nil {
		a.warn(a.m.T("notifier_failed", "reason", clip(err.Error())))
		return ExitFailure
	}
	defer sv.End()
	if args[0] == "install" {
		return a.installNotifier(sv, dir)
	}
	return a.removeNotifier(sv, dir)
}

func (a *App) installNotifier(sv *steps.View, dir string) int {
	if err := notifier.Install(a.env.process(), dir); err != nil {
		return a.notifierFailed(sv, err)
	}
	sv.Finish(stepNotifier, steps.OK, text.Neutralise(a.home(dir)))
	sv.End()
	if sv.Rich() {
		fmt.Fprintln(a.env.Stdout)
	}
	fmt.Fprintln(a.env.Stdout, a.tail(sv, "notifier_first_use"))
	if sv.Rich() {
		fmt.Fprintln(a.env.Stdout)
	}
	return ExitOK
}

func (a *App) removeNotifier(sv *steps.View, dir string) int {
	removed, err := notifier.Remove(dir)
	if err != nil {
		return a.notifierFailed(sv, err)
	}
	detail := text.Neutralise(a.home(dir))
	if !removed {
		detail = a.m.T("notifier_absent_detail")
	}
	sv.Finish(stepNotifier, steps.OK, detail)
	return ExitOK
}

// notifierFailed ends the step as failed and gives the reason under it.
func (a *App) notifierFailed(sv *steps.View, err error) int {
	sv.Fail(a.m.T("notifier_step_failed"))
	sv.End()
	a.warn(a.m.T("notifier_failed", "reason", clip(err.Error())))
	return ExitFailure
}

// checkNotifier is informative: no helper is a normal setup. A helper that is
// there but does not look like ours points at a damaged install.
func (a *App) checkNotifier() Check {
	m, name, dir := a.m, a.m.T("doctor_notifier"), a.env.notifierDir()
	switch {
	case dir == "":
		return good(name, m.T("doctor_notifier_none"))
	case notifier.Installed(dir):
		return good(name, m.T("doctor_notifier_ok", "path", dir))
	case pathExists(dir):
		return bad(name, m.T("doctor_notifier_broken", "path", dir))
	}
	return good(name, m.T("doctor_notifier_off", "path", dir))
}

func pathExists(path string) bool { _, err := os.Lstat(path); return err == nil }
