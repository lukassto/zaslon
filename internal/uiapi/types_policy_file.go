package uiapi

// PolicyFile is the text of the user policy file.
type PolicyFile struct {
	Path   string `json:"path"`
	Text   string `json:"text"`
	Hash   string `json:"hash"`
	Pinned *bool  `json:"pinned"`
	Exists bool   `json:"exists"`
}

// RuleDraft is a draft policy text.
type RuleDraft struct {
	Text string `json:"text"`
}

// RuleError is one problem of a draft.
type RuleError struct {
	Line    int    `json:"line"`
	Message string `json:"message"`
}

// RuleValidation is the result of a validation.
type RuleValidation struct {
	OK     bool        `json:"ok"`
	Errors []RuleError `json:"errors"`
	Rules  int         `json:"rules"`
}

// RuleTryRequest asks for one verdict under a draft.
type RuleTryRequest struct {
	Text    string `json:"text"`
	Command string `json:"command"`
	Tool    string `json:"tool,omitempty"`
	Cwd     string `json:"cwd,omitempty"`
	Taint   string `json:"taint,omitempty"`
}

// RuleTry is the verdict under the draft and under the current rules.
type RuleTry struct {
	Verdict        string  `json:"verdict"`
	Rule           string  `json:"rule"`
	Reason         string  `json:"reason"`
	Message        string  `json:"message"`
	CurrentVerdict string  `json:"current_verdict"`
	CurrentRule    string  `json:"current_rule"`
	Changed        bool    `json:"changed"`
	MatchedSpan    *Span   `json:"matched_span"`
	Layers         []Layer `json:"layers"`
}

// Span is a range of the tried command.
type Span struct {
	Start int `json:"start"`
	End   int `json:"end"`
}
