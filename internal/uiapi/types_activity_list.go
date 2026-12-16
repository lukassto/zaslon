package uiapi

// ActivityList is a page of events.
type ActivityList struct {
	Items      []Event     `json:"items"`
	NextCursor string      `json:"next_cursor"`
	Total      int         `json:"total"`
	Facets     Facets      `json:"facets"`
	Series     []Hour      `json:"series"`
	Index      IndexStatus `json:"index"`
}

// Explain says why an event got its verdict.
type Explain struct {
	Rule        string        `json:"rule"`
	RuleSummary string        `json:"rule_summary"`
	Reason      string        `json:"reason"`
	ReasonText  string        `json:"reason_text"`
	RanAfterAsk *bool         `json:"ran_after_ask"`
	Approval    *ApprovalItem `json:"approval"`
	Related     []Event       `json:"related"`
}

// EventDetail is one event with its explanation.
type EventDetail struct {
	Event   Event   `json:"event"`
	Explain Explain `json:"explain"`
}

// SessionRow summarises one session.
type SessionRow struct {
	ID            string   `json:"id"`
	First         string   `json:"first"`
	Last          string   `json:"last"`
	Calls         int      `json:"calls"`
	Allow         int      `json:"allow"`
	Ask           int      `json:"ask"`
	Deny          int      `json:"deny"`
	Tainted       bool     `json:"tainted"`
	Projects      []string `json:"projects"`
	Hosts         []string `json:"hosts"`
	TaintSource   string   `json:"taint_source"`
	SubagentTypes []string `json:"subagent_types"`
	Ran           int      `json:"ran"`
	Stopped       int      `json:"stopped"`
	// TaintAt is the time of the first tainted call, empty for a clean session.
	TaintAt string `json:"taint_at"`
}

// SessionList is a page of sessions.
type SessionList struct {
	Items      []SessionRow `json:"items"`
	NextCursor string       `json:"next_cursor"`
	// Total counts every session, not the page.
	Total int `json:"total"`
}

// Lane is the calls of one tool inside a session.
type Lane struct {
	Tool  string `json:"tool"`
	Count int    `json:"count"`
	Deny  int    `json:"deny"`
	Ask   int    `json:"ask"`
}

// SessionDetail is one session with its lanes and events.
type SessionDetail struct {
	Session   SessionRow `json:"session"`
	Lanes     []Lane     `json:"lanes"`
	Events    []Event    `json:"events"`
	Truncated bool       `json:"truncated"`
}
