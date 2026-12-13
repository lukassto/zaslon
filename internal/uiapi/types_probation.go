package uiapi

// Probation is the state of a learned approval's first runs.
type Probation struct {
	State   string `json:"state"`
	Runs    int    `json:"runs"`
	Message string `json:"message"`
}

// LearnEvidence is the evidence drawer of one suggestion.
type LearnEvidence struct {
	Suggestion    Suggestion    `json:"suggestion"`
	PerDay        []DayCount    `json:"per_day"`
	Events        []Event       `json:"events"`
	ApprovalAfter *ApprovalItem `json:"approval_after"`
	Probation     *Probation    `json:"probation"`
}

// DismissRequest is the body of a dismissal.
type DismissRequest struct {
	ForDays int `json:"for_days"`
}

// RuleInfo is one rule in force.
type RuleInfo struct {
	ID      string `json:"id"`
	Pack    string `json:"pack"`
	Verdict string `json:"verdict"`
	Summary string `json:"summary"`
	Source  string `json:"source"`
	// Layer is where the rule comes from: embedded in the binary, or the user
	// policy file.
	Layer string `json:"layer"`
	// Hits counts the calls the rule decided in the last 30 days.
	Hits int `json:"hits"`
	// Locked is true for a rule that no policy can relax.
	Locked bool `json:"locked"`
}

// PackInfo counts the rules of a pack.
type PackInfo struct {
	Name   string `json:"name"`
	Source string `json:"source"`
	Rules  int    `json:"rules"`
}

// PolicyRef locates the user policy file.
type PolicyRef struct {
	Path   string `json:"path"`
	Exists bool   `json:"exists"`
	Hash   string `json:"hash"`
	Pinned *bool  `json:"pinned"`
}

// RuleList is the rules page.
type RuleList struct {
	Rules  []RuleInfo `json:"rules"`
	Packs  []PackInfo `json:"packs"`
	Policy PolicyRef  `json:"policy"`
}
