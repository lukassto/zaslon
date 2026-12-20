package popup

import (
	"fmt"
	"os"

	"github.com/lukassto/zaslon/internal/popup/notifier"
	"github.com/lukassto/zaslon/internal/popup/text"
	"github.com/lukassto/zaslon/internal/popup/window"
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
	m, dir := a.m, a.env.notifierDir()
	if len(args) != 1 || dir == "" {
		fmt.Fprintln(a.env.Stderr, m.T("cli_usage"))
		return ExitUsage
	}
	switch args[0] {
	case "install":
		if err := notifier.Install(a.env.process(), dir); err != nil {
			a.warn(m.T("notifier_failed", "reason", clip(err.Error())))
			return ExitFailure
		}
		fmt.Fprintln(a.env.Stdout, text.Neutralise(m.T("notifier_installed", "path", dir)))
		return ExitOK
	case "remove":
		removed, err := notifier.Remove(dir)
		if err != nil {
			a.warn(m.T("notifier_failed", "reason", clip(err.Error())))
			return ExitFailure
		}
		key := "notifier_removed"
		if !removed {
			key = "notifier_absent"
		}
		fmt.Fprintln(a.env.Stdout, text.Neutralise(m.T(key, "path", dir)))
		return ExitOK
	}
	fmt.Fprintln(a.env.Stderr, m.T("cli_usage"))
	return ExitUsage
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
