package uiapi

// Revoked is the answer to a revoke.
type Revoked struct {
	Revoked string `json:"revoked"`
}

// WhySuggested carries the numbers behind a suggestion.
type WhySuggested struct {
	Text            string `json:"text"`
	MinRuns         int    `json:"min_runs"`
	MinDistinctDays int    `json:"min_distinct_days"`
	WindowDays      int    `json:"window_days"`
}

// Suggestion is a learn suggestion.
type Suggestion struct {
	ID                       string       `json:"id"`
	Rule                     string       `json:"rule"`
	Pack                     string       `json:"pack"`
	Shape                    string       `json:"shape"`
	Tool                     string       `json:"tool"`
	Project                  string       `json:"project"`
	Runs                     int          `json:"runs"`
	DistinctDays             int          `json:"distinct_days"`
	FirstSeen                string       `json:"first_seen"`
	LastSeen                 string       `json:"last_seen"`
	SuggestedLifetimeSeconds int          `json:"suggested_lifetime_seconds"`
	Reason                   string       `json:"reason"`
	WhySuggested             WhySuggested `json:"why_suggested"`
	// Classify is the class that accepting gives to an unlisted tool. The
	// suggestion makes no approval then, see the learn command.
	Classify string `json:"classify"`
}

// Dismissed is a hidden suggestion.
type Dismissed struct {
	ID      string `json:"id"`
	Rule    string `json:"rule"`
	Shape   string `json:"shape"`
	Project string `json:"project"`
	At      string `json:"at"`
	Until   string `json:"until"`
	Active  bool   `json:"active"`
}

// HeldBack is a pattern that is never suggested.
type HeldBack struct {
	Shape   string `json:"shape"`
	Project string `json:"project"`
	Reason  string `json:"reason"`
}

// LearnState is the learn page.
type LearnState struct {
	Suggestions []Suggestion   `json:"suggestions"`
	Dismissed   []Dismissed    `json:"dismissed"`
	Approvals   []ApprovalItem `json:"approvals"`
	HeldBack    []HeldBack     `json:"held_back"`
}

// DayCount is a count for one UTC day.
type DayCount struct {
	Day   string `json:"day"`
	Count int    `json:"count"`
}
