package uiapi

// NeedRef points at the thing a need item is about.
type NeedRef struct {
	Type string `json:"type"`
	ID   string `json:"id"`
}

// NeedItem is one card of "Needs you".
type NeedItem struct {
	ID           string        `json:"id"`
	Kind         string        `json:"kind"`
	Severity     string        `json:"severity"`
	Title        string        `json:"title"`
	Detail       string        `json:"detail"`
	Project      string        `json:"project"`
	Created      string        `json:"created"`
	Ref          NeedRef       `json:"ref"`
	Actions      []string      `json:"actions"`
	SnoozedUntil *string       `json:"snoozed_until"`
	Evidence     []EvidenceRow `json:"evidence"`
	// Sample is the command shape or the scope the card is about, empty when
	// it has none. Rule is the rule that decided the calls behind it.
	Sample string `json:"sample"`
	Rule   string `json:"rule"`
	// Approve and Dismiss say what the two buttons do. Approve is empty for a
	// card that only opens a page. Loosens is set when approving lowers
	// protection.
	Approve string `json:"approve"`
	Dismiss string `json:"dismiss"`
	Loosens string `json:"loosens"`
}

// EvidenceRow is one labelled fact on a need card.
type EvidenceRow struct {
	Label string `json:"label"`
	Value string `json:"value"`
}

// NeedsYou is the queue.
type NeedsYou struct {
	Items   []NeedItem `json:"items"`
	Snoozed int        `json:"snoozed"`
}

// Snooze is the body of "Later".
type Snooze struct {
	Hours int `json:"hours"`
}

// Facets are the counts the filter bar shows.
type Facets struct {
	Verdict   []Count `json:"verdict"`
	Tool      []Count `json:"tool"`
	Rule      []Count `json:"rule"`
	Project   []Count `json:"project"`
	Event     []Count `json:"event"`
	DecidedBy []Count `json:"decided_by"`
	// Agent counts the host program that made the call, Subagent stays empty until the log records subagent types.
	Agent    []Count `json:"agent"`
	Subagent []Count `json:"subagent"`
	Session  []Count `json:"session"`
	// ConfirmedBy counts `ui`, `cli` and `none`.
	ConfirmedBy []Count `json:"confirmed_by"`
}

// Hour is one bucket of the hourly series.
type Hour struct {
	Time  string `json:"time"`
	Allow int    `json:"allow"`
	Ask   int    `json:"ask"`
	Deny  int    `json:"deny"`
}
