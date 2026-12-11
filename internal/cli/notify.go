package cli

import (
	"context"
	"encoding/json"
	"io"
	"slices"
	"time"

	"github.com/lukassto/zaslon/internal/app"
	"github.com/lukassto/zaslon/internal/config"
	"github.com/lukassto/zaslon/internal/doctor"
	"github.com/lukassto/zaslon/internal/hook"
)

// bell is the terminal bell character.
const bell = "\a"

// notifyRedaction is the event of notify.on for a secret removed from an
// output. The other events are the verdicts ask and deny.
const notifyRedaction = "redaction"

// maxNotifyLabels bounds the labels of one redaction payload, so the document
// always fits the pipe of the command at once.
const maxNotifyLabels = 64

// Detacher starts a program in the background and returns at once, without
// waiting for it. The program reads stdin, which is written before Start
// returns, and is ended after timeout when it is still running. The program is
// started without a shell and its output is dropped. The composition root
// implements it, this package starts no process of its own.
type Detacher interface {
	Start(ctx context.Context, name string, stdin []byte, timeout time.Duration) error
}

// notifyRun implements app.Notifier and app.RedactionNotifier from the notify.*
// settings. It is best effort: a failing command never changes a verdict.
type notifyRun struct {
	on      []string
	bell    bool
	command string
	out     io.Writer
	run     doctor.Runner
	detach  Detacher
	timeout time.Duration
}

// notifier is the hook's notifier: the local one of the notify.* settings and,
// when notify.yml exists, the queue of the remote channels. Without either it
// is nil, as it always was.
func (s shared) notifier(c config.Config) app.Notifier {
	var local app.Notifier
	if c.Notify.Bell || c.Notify.Command != "" {
		local = notifyRun{
			on: c.Notify.On, bell: c.Notify.Bell, command: c.Notify.Command, out: s.Err, run: s.Runner, detach: s.Detach,
			timeout: c.NotifyTimeout(),
		}
	}
	if q, ok := s.notifyQueue(c); ok {
		q.local = local
		return q
	}
	return local
}

// Notify implements app.Notifier. A call that needs a decision rings the bell
// and runs the command with the verdict and the rule id as arguments, for each
// verdict that notify.on lists.
func (n notifyRun) Notify(ctx context.Context, d hook.Decision) {
	if !slices.Contains(n.on, d.Verdict) {
		return
	}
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

// redactionPayload is the JSON document the command reads on its standard
// input. It names what was found by label, never the text.
type redactionPayload struct {
	Event     string   `json:"event"`
	Labels    []string `json:"labels"`
	Tool      string   `json:"tool"`
	SessionID string   `json:"session_id"`
	AgentType string   `json:"agent_type"`
	Subagent  bool     `json:"subagent"`
}

// NotifyRedaction implements app.RedactionNotifier. The command is started in
// the background and gets the payload on its standard input, so no value ever
// appears in an argument list or a shell. The bell does not ring: the answer
// of a PostToolUse hook is not where a person looks.
func (n notifyRun) NotifyRedaction(ctx context.Context, nt app.RedactionNotice) {
	if !slices.Contains(n.on, notifyRedaction) || n.command == "" || n.detach == nil {
		return
	}
	labels := nt.Labels
	if len(labels) > maxNotifyLabels {
		labels = labels[:maxNotifyLabels]
	}
	data, err := json.Marshal(redactionPayload{
		Event: notifyRedaction, Labels: labels, Tool: nt.Tool, SessionID: nt.Session, AgentType: nt.AgentType, Subagent: nt.Subagent,
	})
	if err != nil {
		return
	}
	_ = n.detach.Start(ctx, n.command, data, n.timeout)
}
