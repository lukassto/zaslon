package uiapi

// SearchMatch is one word of the question that matched the text of a rule.
// Via is the word the question had when Term is one of its synonyms, empty
// when Term was typed.
type SearchMatch struct {
	Term string `json:"term"`
	Via  string `json:"via"`
}

// SearchRuleRef names the rule behind a rule group.
type SearchRuleRef struct {
	ID      string `json:"id"`
	Verdict string `json:"verdict"`
	Source  string `json:"source"`
	Summary string `json:"summary"`
}

// SearchGroup holds the matching events of one rule or one session. A rule
// group carries the rule and the words that matched it, a session group the
// session. Count and Items are the calls of the rule, or the matching calls of
// the session.
type SearchGroup struct {
	Kind    string         `json:"kind"`
	Key     string         `json:"key"`
	Count   int            `json:"count"`
	Items   []Event        `json:"items"`
	Rule    *SearchRuleRef `json:"rule"`
	Session *SessionRow    `json:"session"`
	Matched []SearchMatch  `json:"matched"`
}

// SearchResults is the answer of the search route: one page of groups.
type SearchResults struct {
	Query string `json:"query"`
	// Rules counts every rule that the words match, not only the page.
	Rules  int           `json:"rules"`
	Groups []SearchGroup `json:"groups"`
	// NextCursor is empty on the last page of groups.
	NextCursor string `json:"next_cursor"`
	// TotalGroups counts every group of the requested kind, not the page.
	TotalGroups int `json:"total_groups"`
}

// SearchSynonyms is the table of words that a search treats as one. The
// command palette ranks with the same table.
type SearchSynonyms struct {
	Synonyms map[string][]string `json:"synonyms"`
}
