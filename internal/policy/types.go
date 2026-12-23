// This file holds the types shared with the code that wires the engine to a
// host (internal/app): keep them stable, add fields, never rename or remove one.

package policy

// Verdict is the outcome of evaluating one call.
type Verdict string

// Verdicts. Deny beats ask beats allow when several rules match.
const (
	Allow Verdict = "allow"
	Ask   Verdict = "ask"
	Deny  Verdict = "deny"
)

// Call is a tool call in a host independent form. The wiring layer fills it
// from the host's hook input. Fields that do not apply to a tool stay empty.
type Call struct {
	// Tool is the host's tool name, for example Bash, Read, Edit, WebFetch or mcp__server__tool.
	Tool string
	// Command is the shell command text for Bash-like tools.
	Command string
	// Paths are the file paths the call reads or writes (Read, Edit, Write, MultiEdit, NotebookEdit, Grep, Glob).
	Paths []string
	// Write is true when Paths are written and false when they are read.
	Write bool
	// URL is the target of WebFetch-like tools.
	URL string
	// ClaimedReason is the agent's own "# reason:" text. It is shown to the human
	// and never changes the verdict. It is untrusted and already sanitised.
	ClaimedReason string
	// Session is the host's session id, used for taint state and the audit log.
	Session string
	// Scratchpad is the scratchpad directory of the session, as the host reports
	// it. It is empty for a host that does not send one, and the rules that ask
	// about it then do not match.
	Scratchpad string
	// Cwd is the working directory of the call, ProjectDir the project root, Home the user's home.
	Cwd, ProjectDir, Home string
	// AgentID and AgentType say which agent made the call. The host sets an
	// AgentID only inside a subagent, so a call without one is the main
	// session. AgentType is the sanitised type the host named, for example
	// "researcher", and may be set in a main session started as an agent.
	AgentID, AgentType string
	// Input is the raw tool input for rules that need a field the normalisation does not cover.
	Input map[string]any
}

// Subagent reports whether a subagent made the call.
func (c *Call) Subagent() bool { return c.AgentID != "" }

// Step records how one rule judged a call, for `zaslon explain`.
type Step struct {
	RuleID  string
	Matched bool
	Verdict Verdict
	Why     string
}

// ContextFact is one context fact that a rule tested, for `zaslon explain`.
type ContextFact struct {
	// Name is the fact, for example dirty_files.
	Name string
	// Value is true, false, a count, or empty when the fact is unknown.
	Value string
	// Detail is the branch, context name or count text, when there is one.
	Detail string
	// Known is false when the probe failed or ran out of time.
	Known bool
}

// Trigger says which part of a compound shell line a rule matched, so that the
// agent repeats only the harmless rest. The zero value names nothing.
type Trigger struct {
	// Part counts the top level parts of the line from 1, Parts is how many
	// there are. Both are 0 for the text of a command inside a substitution,
	// which has no number.
	Part, Parts int
	// Segment is the source text of the part: all commands of a pipeline joined
	// with " | ". It may hold a secret, so a caller shows it redacted.
	Segment string
}

// Decision is the verdict for one call with everything needed to explain it.
type Decision struct {
	Verdict Verdict
	// RuleID names the rule that decided, for example "git.force-push".
	RuleID string
	// Locked is true when a locked rule asks or denies on the call, whichever
	// rule decided. Nothing a person grants or approves may lower such a call.
	Locked bool
	// Reason is one sentence for the human and the agent, without secret text.
	Reason string
	// Intent is the parsed meaning of the call, for example "force-push to origin/main".
	Intent string
	// Alternative is an allowed way to reach the goal, or empty when there is none.
	Alternative string
	// Message is the one-line cause for the agent, empty when the rule has none
	// and Reason applies.
	Message string
	// FixSuggestion is a concrete safer step for the agent, empty when the
	// rule has none and Alternative applies.
	FixSuggestion string
	// Blast is the measurement kind of the deciding rule, empty when it has
	// none. The app layer turns it into a line of numbers.
	Blast string
	// Trigger names the part of a compound shell line that the deciding rule
	// matched. It is the zero value for a call that has one part.
	Trigger Trigger
	// Refs are the references of the decoys behind a canary rule, for the audit
	// log. They are short hashes, never values.
	Refs []string
	// RedirectRule is the id of the rule whose redirect applies to the call, or
	// empty. For an ask it is RuleID. For an allow it names a rule that only
	// exists to carry a redirect: RuleID stays default.allow then.
	RedirectRule string
	// Facts are the context facts that the deciding rule looked at.
	Facts []ContextFact
	// Trace lists every rule that was evaluated and its outcome.
	Trace []Step
}
