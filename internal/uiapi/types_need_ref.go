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
	Agent     []Count `json:"agent"`
	Subagent  []Count `json:"subagent"`
}

// Hour is one bucket of the hourly series.
type Hour struct {
	Time  string `json:"time"`
	Allow int    `json:"allow"`
	Ask   int    `json:"ask"`
	Deny  int    `json:"deny"`
}
