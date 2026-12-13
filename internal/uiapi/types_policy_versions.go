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
	// YAML is the rule as written in its policy file.
	YAML string `json:"yaml"`
	// Reason says why the rule exists. Tags are the pack and the blast class.
	Reason string   `json:"reason"`
	Tags   []string `json:"tags"`
	// Examples are the golden examples of the rule.
	Examples RuleExamples `json:"examples"`
	Rule     RuleInfo     `json:"rule"`
	Hits     RuleHits     `json:"hits"`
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

// RuleExamples are the commands a rule must match and must leave alone.
type RuleExamples struct {
	Match    []string `json:"match"`
	NotMatch []string `json:"not_match"`
}
