package uiapi

// SearchReason is a reason code in a search result.
type SearchReason struct {
	Reason string `json:"reason"`
	Count  int    `json:"count"`
}

// SearchSession is a session in a search result.
type SearchSession struct {
	ID    string `json:"id"`
	Last  string `json:"last"`
	Calls int    `json:"calls"`
}

// SearchGroup holds the matching events of one rule or one session.
type SearchGroup struct {
	Kind  string  `json:"kind"`
	Key   string  `json:"key"`
	Count int     `json:"count"`
	Items []Event `json:"items"`
}

// SearchResults is the answer of the search route.
type SearchResults struct {
	Query    string          `json:"query"`
	Rules    []SearchRule    `json:"rules"`
	Shapes   []SearchShape   `json:"shapes"`
	Reasons  []SearchReason  `json:"reasons"`
	Sessions []SearchSession `json:"sessions"`
	Groups   []SearchGroup   `json:"groups"`
}
