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

// RuleExamples are the commands a rule must match and must leave alone.
type RuleExamples struct {
	Match    []string `json:"match"`
	NotMatch []string `json:"not_match"`
}
