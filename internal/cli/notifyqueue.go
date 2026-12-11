package cli

import (
	"context"
	"path/filepath"

	"github.com/lukassto/zaslon/internal/app"
	"github.com/lukassto/zaslon/internal/config"
	"github.com/lukassto/zaslon/internal/hook"
	"github.com/lukassto/zaslon/internal/notify"
)

// eventQueue is where the hook puts events for the remote channels. It is the
// outbox of internal/notify: the hook appends a small file and does nothing
// else. It never reads notify.yml and never touches the network.
type eventQueue interface {
	Add(kind notify.Kind, rule, project string) error
}

// queueNotifier adds the events of the remote channels next to the local
// notifier. The local one behaves exactly as without the queue: it is called
// first and with the same arguments, and a failure of the queue changes nothing
// about a verdict.
type queueNotifier struct {
	local app.Notifier
	queue eventQueue
	// project is the base name of the project directory.
	project string
}

// Notify implements app.Notifier. Only an ask waits for a person, a deny does
// not.
func (n queueNotifier) Notify(ctx context.Context, d hook.Decision) {
	if n.local != nil {
		n.local.Notify(ctx, d)
	}
	if d.Verdict == hook.VerdictAsk {
		_ = n.queue.Add(notify.KindAskWaiting, d.RuleID, n.project)
	}
}

// NotifyRedaction implements app.RedactionNotifier. The labels, the tool and the
// session stay out of the event: it says that a secret was removed and where.
func (n queueNotifier) NotifyRedaction(ctx context.Context, nt app.RedactionNotice) {
	if rn, ok := n.local.(app.RedactionNotifier); ok {
		rn.NotifyRedaction(ctx, nt)
	}
	_ = n.queue.Add(notify.KindSecretRedacted, "", n.project)
}

// notifyQueue opens the outbox when notify.yml exists. The check is one stat of
// the file, so a person who never set up remote notifications gets no queue and
// no file is written.
func (s shared) notifyQueue(c config.Config) (queueNotifier, bool) {
	w := s.Notify
	if w.FS == nil || w.Rand == nil {
		return queueNotifier{}, false
	}
	cfg, err := notify.DefaultConfig()
	if err != nil {
		return queueNotifier{}, false
	}
	if _, err := w.FS.Stat(s.notifySettingsPath(cfg)); err != nil {
		return queueNotifier{}, false
	}
	dir, err := s.stateDir(c)
	if err != nil {
		return queueNotifier{}, false
	}
	box := notify.Outbox{
		FS: w.FS, Dir: filepath.Join(dir, cfg.Files.Dir, cfg.Files.Outbox), Cfg: cfg, Now: s.Now, Rand: w.Rand,
	}
	return queueNotifier{queue: box, project: filepath.Base(s.projectDir())}, true
}

// notifySettingsPath is notify.yml, next to config.yml.
func (s shared) notifySettingsPath(cfg notify.Config) string {
	return filepath.Join(s.configRoot(), cfg.Files.Settings)
}
