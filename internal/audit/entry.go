package audit

// FormatVersion is the version of the entry layout, kept in the "v" field of
// every line. It belongs to the code that writes and reads it, so it is not
// configuration. The canonical JSON of an entry is hashed, so an old line is
// never rewritten: a log is read by the rules of the version each line
// declares, and a line of a newer version is refused with a clear message. A
// new version needs a reader for the old one and a fixture chain in
// tests/upgrade.
const FormatVersion = 1

// Genesis is the "prev" value of the first entry of a chain with the embedded
// configuration. The configuration is the source of the value; a test keeps
// this constant equal to it, and the code itself uses [Config.GenesisValue].
const Genesis = "0000000000000000000000000000000000000000000000000000000000000000"

// Entry is one audit record. Callers fill the descriptive fields. Append sets
// Version, Time, Prev and Hash, and replaces Session by its hash.
type Entry struct {
	Version int `json:"v"`
	// Time is UTC in RFC 3339 with nanoseconds.
	Time string `json:"time"`
	// Session is a truncated SHA-256 of the host's session id, never the id.
	Session string `json:"session,omitempty"`
	// Event is the kind of record: "pre", "post", "doctor", "rotate" and so on.
	Event string `json:"event"`
	Tool  string `json:"tool,omitempty"`
	// Verdict is the decision: allow, ask, deny or defer.
	Verdict string `json:"verdict,omitempty"`
	// Rule is the id of the rule that decided.
	Rule string `json:"rule,omitempty"`
	// Monitored marks a pre entry whose verdict was only observed: Verdict and
	// Rule say what would have applied, the hook answered allow.
	Monitored bool `json:"monitored,omitempty"`
	// Reason is a stable reason code, not prose that could quote content.
	Reason string `json:"reason,omitempty"`
	// InputSHA256 is the hex SHA-256 of the command or input, see [HashInput].
	InputSHA256 string `json:"input_sha256,omitempty"`
	// Preview is an optional redacted excerpt supplied by the caller, capped at Config.Limits.MaxPreview bytes.
	Preview string `json:"preview,omitempty"`
	Host    string `json:"host,omitempty"`
	// ToolUse is the host's id of the tool call. A "pre" entry with an ask and
	// a "post" entry with the same id mean the person let the call run.
	ToolUse string `json:"tool_use,omitempty"`
	// Project is the project directory of the call.
	Project string `json:"project,omitempty"`
	// Shape is the generalised, redacted shape of a call the guard asked
	// about, see internal/approval. It is never the raw command.
	Shape string `json:"shape,omitempty"`
	// Rewrite is the shape of the command a redirect ran in place of the
	// original, whose shape is in Shape. Neither holds operands.
	Rewrite string `json:"rewrite,omitempty"`
	// Tainted marks a call of a session that had seen untrusted content.
	Tainted bool `json:"tainted,omitempty"`
	// Approval is the id of the approval that lowered an ask to allow.
	Approval string `json:"approval,omitempty"`
	// ConfirmedBy says who confirmed a learned approval: "ui" for a client
	// that asked a person outside the agent, see `zaslon learn --apply`. The
	// log cannot prove the click happened, it records what the caller claimed.
	ConfirmedBy   string `json:"confirmed_by,omitempty"`
	ZaslonVersion string `json:"zaslon_version,omitempty"`
	// Prev is the hash of the previous entry, or [Genesis].
	Prev string `json:"prev"`
	// Hash is the SHA-256 over this entry's canonical JSON without the Hash field.
	Hash string `json:"hash,omitempty"`
}
