package uiapi

// Arm is the body of the switch for changes.
type Arm struct {
	Enabled bool `json:"enabled"`
}

// Event is one audit entry as the dashboard shows it.
type Event struct {
	ID          string `json:"id"`
	Time        string `json:"time"`
	Session     string `json:"session"`
	Event       string `json:"event"`
	Tool        string `json:"tool"`
	Verdict     string `json:"verdict"`
	Rule        string `json:"rule"`
	Monitored   bool   `json:"monitored"`
	Reason      string `json:"reason"`
	InputSHA256 string `json:"input_sha256"`
	Preview     string `json:"preview"`
	Shape       string `json:"shape"`
	Host        string `json:"host"`
	Project     string `json:"project"`
	Tainted     bool   `json:"tainted"`
	Approval    string `json:"approval"`
	ConfirmedBy string `json:"confirmed_by"`
	ToolUse     string `json:"tool_use"`
	DecidedBy   string `json:"decided_by"`
	Outcome     string `json:"outcome"`
}

// Totals counts the calls of a period.
type Totals struct {
	Calls     int     `json:"calls"`
	Allow     int     `json:"allow"`
	Ask       int     `json:"ask"`
	Deny      int     `json:"deny"`
	Monitored int     `json:"monitored"`
	AskRate   float64 `json:"ask_rate"`
}

// Day is one point of the daily series.
type Day struct {
	Day   string `json:"day"`
	Allow int    `json:"allow"`
	Ask   int    `json:"ask"`
	Deny  int    `json:"deny"`
}

// Breakdowns are the four dimensions of the overview.
type Breakdowns struct {
	Rules    Breakdown `json:"rules"`
	Tools    Breakdown `json:"tools"`
	Projects Breakdown `json:"projects"`
	Verdicts Breakdown `json:"verdicts"`
	// DecidedBy counts who decided: see Event.DecidedBy for the values.
	DecidedBy Breakdown `json:"decided_by"`
}

// ChainState is the result of the last check of the log itself.
type ChainState struct {
	OK      *bool `json:"ok"`
	Entries int   `json:"entries"`
}

// Overview is the first page.
type Overview struct {
	Since           string      `json:"since"`
	Until           string      `json:"until"`
	Days            int         `json:"days"`
	Totals          Totals      `json:"totals"`
	Previous        Totals      `json:"previous"`
	Series          []Day       `json:"series"`
	Breakdowns      Breakdowns  `json:"breakdowns"`
	Sessions        int         `json:"sessions"`
	TaintedSessions int         `json:"tainted_sessions"`
	Chain           ChainState  `json:"chain"`
	Index           IndexStatus `json:"index"`
}
