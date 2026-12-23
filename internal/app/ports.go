package app

import (
	"context"
	"encoding/json"

	"github.com/lukassto/zaslon/internal/audit"
	"github.com/lukassto/zaslon/internal/hook"
	"github.com/lukassto/zaslon/internal/policy"
	"github.com/lukassto/zaslon/internal/taint"
	"github.com/lukassto/zaslon/internal/taint/provenance"
)

// Judge is the policy engine as the app layer needs it. internal/policy's
// Engine satisfies it, tests pass fakes.
type Judge interface {
	// Evaluate decides about a call given the session's trust state.
	Evaluate(call policy.Call, st taint.State) policy.Decision
	// Explain is Evaluate with the full rule trace in Decision.Trace.
	Explain(call policy.Call, st taint.State) policy.Decision
}

// ownOutputJudge is implemented by a [Judge] that knows the saved output of the
// own session. The fingerprint recording asks it so that a read the policy does
// not count as a credential read is not recorded as one. A judge without it
// keeps the earlier behaviour.
type ownOutputJudge interface {
	// OwnSessionOutput reports whether the path is saved output of the call's
	// own session.
	OwnSessionOutput(call policy.Call, path string) bool
}

// TaintStore is the per-session trust state. [taint.Store] satisfies it.
type TaintStore interface {
	// Get returns the state of a session. On an error it still returns a
	// pessimistic state, see the taint package.
	Get(session string) (taint.State, error)
	// Mark records that untrusted content entered the session.
	Mark(session string, src taint.Source, opts ...taint.MarkOption) error
	// Block records that a call of the session was held back by its taint.
	Block(session string) error
}

// Provenance follows single values from untrusted output into later calls.
// [provenance.Tracker] satisfies it. A nil Provenance in [Deps] switches the
// feature off.
type Provenance interface {
	// Record remembers the values of an untrusted output.
	Record(session, tool string, response json.RawMessage, input map[string]any) error
	// Check returns the values of a call that came from untrusted output and
	// are new to the user.
	Check(session, tool, projectDir string, input map[string]any) ([]provenance.Hit, error)
	// LearnPrompt remembers the values the user typed.
	LearnPrompt(session, prompt string) error
	// Escalates says whether a hit of this kind raises an allow to ask.
	Escalates(k provenance.Kind) bool
}

// AuditSink appends to the audit log. [audit.Log] satisfies it.
type AuditSink interface {
	Append(e audit.Entry) error
}

// Notifier tells a human that a call needs a decision. Implementations are
// best effort and must not block for long. One that also implements
// [RedactionNotifier] is told when a secret was removed from an output.
type Notifier interface {
	Notify(ctx context.Context, d hook.Decision)
}

// AskCounter counts the asks of a rule within a session. [SessionAskCounter]
// satisfies it, tests pass fakes.
type AskCounter interface {
	// Bump counts one more ask of the rule in the session and returns the new
	// total. On an error the total is unknown, and the caller must not change
	// anything because of it.
	Bump(session, rule string) (int, error)
}
