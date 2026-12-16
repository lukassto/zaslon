package uiapi

// RuleFromEventRequest asks for a draft rule for one recorded call. Verdict,
// Scope and Width are the choices of the person; empty means the default the
// server proposes.
type RuleFromEventRequest struct {
	Event   string `json:"event"`
	Verdict string `json:"verdict,omitempty"`
	Scope   string `json:"scope,omitempty"`
	Width   string `json:"width,omitempty"`
}

// RuleFromEvent is a draft rule for one recorded call. It is text only: the
// page puts the block into its editor, where validation, try, replay and the
// confirmed save take over. The draft is built from the shape of the call, never
// from the raw tool input, so it holds no secret.
type RuleFromEvent struct {
	Event   string `json:"event"`
	Tool    string `json:"tool"`
	Shape   string `json:"shape"`
	Project string `json:"project"`
	// Verdict, Scope and Width are the choices the block was built with.
	Verdict string `json:"verdict"`
	Scope   string `json:"scope"`
	Width   string `json:"width"`
	// Verdicts, Scopes and Widths list what the person may pick for this call.
	// A verdict is missing when the call must stay at its verdict.
	Verdicts []string `json:"verdicts"`
	Scopes   []string `json:"scopes"`
	Widths   []string `json:"widths"`
	// Match says in short what the rule names: a command start, an exact
	// command or a tool.
	Match  string `json:"match"`
	RuleID string `json:"rule_id"`
	Intent string `json:"intent"`
	Reason string `json:"reason"`
	// Block is the YAML of one rule, indented for the rules list of a policy
	// file. It is empty when Refusal is set.
	Block string `json:"block"`
	// Refusal says in words why no rule can be drafted with these choices.
	Refusal string `json:"refusal"`
}
