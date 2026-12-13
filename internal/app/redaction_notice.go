package app

import (
	"context"
	"encoding/json"
	"slices"
	"sort"

	"github.com/lukassto/zaslon/internal/hook"
)

// RedactionNotice tells a person that a secret was removed from a tool output.
// It names what was found by the label of the rule, never the text, and holds
// no part of the output.
type RedactionNotice struct {
	// Labels are the catalogue labels that found a secret, sorted. A notice only
	// carries the labels that are new in the session.
	Labels []string
	// Tool is the host tool whose output held the secret.
	Tool string
	// Session is the host session id.
	Session string
	// AgentType is the type of the subagent that ran the tool, empty for the
	// main session. Subagent says whether it was a subagent at all.
	AgentType string
	Subagent  bool
}

// RedactionNotifier is the optional second interface of a [Notifier]. A
// notifier that has it is told about redactions, one that does not is not.
type RedactionNotifier interface {
	NotifyRedaction(ctx context.Context, n RedactionNotice)
}

// Suffix of the per-session file that remembers which labels were announced.
// The taint store must list it as a sidecar suffix, which is how a session
// cleanup removes it.
const notifiedSuffix = ".notified.json"

// maxNotifiedLabels bounds the labels remembered per session. A session that
// finds more kinds than this is leaking secrets of every kind, and the notice
// of the first ones has told the person.
const maxNotifiedLabels = 256

// maxLabelRunes keeps one label to a name.
const maxLabelRunes = 80

// noticeRedaction sends one notice for the labels of a redaction that the
// session has not announced yet. A label is announced once per session, so a
// secret that appears in every output does not become a flood. When the record
// cannot be read or written every label counts as new: a silent leak is worse
// than a repeated notice.
func (e *Evaluator) noticeRedaction(ctx context.Context, in hook.Input, counts map[string]int) {
	rn, ok := e.d.Notify.(RedactionNotifier)
	if !ok || len(counts) == 0 {
		return
	}
	labels := make([]string, 0, len(counts))
	for l := range counts {
		if s := hook.Sanitize(l, maxLabelRunes); s != "" {
			labels = append(labels, s)
		}
	}
	sort.Strings(labels)
	labels = slices.Compact(labels)
	fresh := e.newLabels(in.SessionID, labels)
	if len(fresh) == 0 {
		return
	}
	rn.NotifyRedaction(ctx, RedactionNotice{
		Labels: fresh, Tool: hook.Sanitize(in.ToolName, maxLabelRunes), Session: hook.Sanitize(in.SessionID, maxLabelRunes),
		AgentType: hook.Sanitize(in.AgentType, maxAgentType), Subagent: in.AgentID != "",
	})
}

// newLabels records the labels in the session and returns the ones that were
// not recorded before.
func (e *Evaluator) newLabels(session string, labels []string) []string {
	files, ok := e.d.Taint.(SessionFiles)
	if !ok || session == "" {
		return labels
	}
	var fresh []string
	err := files.UpdateSidecar(session, notifiedSuffix, func(old []byte) ([]byte, error) {
		var seen []string
		if len(old) > 0 {
			if err := json.Unmarshal(old, &seen); err != nil {
				seen = nil // a damaged record only means more notices
			}
		}
		fresh = fresh[:0]
		for _, l := range labels {
			if !slices.Contains(seen, l) {
				fresh = append(fresh, l)
			}
		}
		if len(fresh) == 0 {
			return old, nil
		}
		all := slices.Concat(seen, fresh)
		if len(all) > maxNotifiedLabels {
			all = all[len(all)-maxNotifiedLabels:]
		}
		return json.Marshal(all)
	})
	if err != nil {
		e.report(err)
		return labels
	}
	return fresh
}
