package uiapi

// PolicyVersions lists the saved versions, newest first.
type PolicyVersions struct {
	Items []PolicyVersion `json:"items"`
}

// PolicyRestore names the version to restore.
type PolicyRestore struct {
	ID string `json:"id"`
}

// RuleHits are the counts of one rule from the index.
type RuleHits struct {
	Total    int        `json:"total"`
	Allow    int        `json:"allow"`
	Ask      int        `json:"ask"`
	Deny     int        `json:"deny"`
	LastSeen string     `json:"last_seen"`
	PerDay   []DayCount `json:"per_day"`
}

// RuleDetail is one rule with its hits.
type RuleDetail struct {
	Rule RuleInfo `json:"rule"`
	Hits RuleHits `json:"hits"`
}

// DraftReply is the answer of the draft route.
type DraftReply struct {
	Available bool   `json:"available"`
	Message   string `json:"message"`
}

// SearchRule is a rule in a search result.
type SearchRule struct {
	ID      string `json:"id"`
	Verdict string `json:"verdict"`
	Summary string `json:"summary"`
	Hits    int    `json:"hits"`
}

// SearchShape is a command shape in a search result.
type SearchShape struct {
	Shape   string `json:"shape"`
	Project string `json:"project"`
	Count   int    `json:"count"`
}
