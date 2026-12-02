package cli

import (
	"context"
	"io"
	"time"

	"github.com/lukassto/zaslon/internal/app"
	"github.com/lukassto/zaslon/internal/config"
	"github.com/lukassto/zaslon/internal/doctor"
	"github.com/lukassto/zaslon/internal/hook"
)

// bell is the terminal bell character.
const bell = "\a"

// notifyRun implements app.Notifier from the notify.* settings. It is best
// effort: a failing command never changes a verdict.
type notifyRun struct {
	bell    bool
	command string
	out     io.Writer
	run     doctor.Runner
	timeout time.Duration
}

func (s shared) notifier(c config.Config) app.Notifier {
	if !c.Notify.Bell && c.Notify.Command == "" {
		return nil
	}
	return notifyRun{bell: c.Notify.Bell, command: c.Notify.Command, out: s.Err, run: s.Runner, timeout: c.NotifyTimeout()}
}

// Notify implements app.Notifier.
func (n notifyRun) Notify(ctx context.Context, d hook.Decision) {
	if n.bell {
		_, _ = io.WriteString(n.out, bell)
	}
	if n.command == "" || n.run == nil {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, n.timeout)
	defer cancel()
	_, _ = n.run.Run(ctx, n.command, d.Verdict, d.RuleID)
}
