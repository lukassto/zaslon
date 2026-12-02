package replay

// Verdicts counts calls per verdict.
type Verdicts struct {
	Allow int `json:"allow"`
	Ask   int `json:"ask"`
	Deny  int `json:"deny"`
}

// RuleCount is how often one rule decided with one verdict.
type RuleCount struct {
	Rule    string `json:"rule"`
	Verdict string `json:"verdict"`
	Count   int    `json:"count"`
}

// Shape is a redacted, generalised call and how often it occurred.
type Shape struct {
	Shape string `json:"shape"`
	Rule  string `json:"rule"`
	Count int    `json:"count"`
}

// Transition counts calls whose verdict differs between the two policies.
type Transition struct {
	From  string `json:"from"`
	To    string `json:"to"`
	Count int    `json:"count"`
}

// DiffExample is one call that the second policy judges differently.
type DiffExample struct {
	Shape    string `json:"shape"`
	From     string `json:"from"`
	To       string `json:"to"`
	FromRule string `json:"from_rule"`
	ToRule   string `json:"to_rule"`
}

// Comparison is the result of the second policy of --compare.
type Comparison struct {
	Verdicts    Verdicts      `json:"verdicts"`
	Rules       []RuleCount   `json:"rules"`
	Changed     int           `json:"changed"`
	Transitions []Transition  `json:"transitions"`
	Examples    []DiffExample `json:"examples"`
}

// Report is the whole result. It holds redacted text only.
type Report struct {
	Agent        string   `json:"agent"`
	Files        int      `json:"files"`
	Sessions     int      `json:"sessions"`
	Calls        int      `json:"calls"`
	SkippedLines int      `json:"skipped_lines"`
	Verdicts     Verdicts `json:"verdicts"`
	// Rules lists every rule that decided at least one call, except plain
	// allows without a rule id.
	Rules    []RuleCount `json:"rules"`
	TopAsked []Shape     `json:"top_asked"`
	Stopped  []Shape     `json:"would_have_stopped"`
	// ShapesDropped counts calls whose shape was not kept after the limit.
	ShapesDropped int `json:"shapes_dropped"`
	// The history ran to the end, so asks and denies on it estimate how often
	// the policy interrupts work that was fine.
	AskPer100     float64     `json:"ask_per_100_calls"`
	DenyPer100    float64     `json:"deny_per_100_calls"`
	AskPerSession float64     `json:"ask_per_session"`
	Compare       *Comparison `json:"compare,omitempty"`
}

func (v *Verdicts) add(verdict string) {
	switch verdict {
	case VerdictAllow:
		v.Allow++
	case VerdictDeny:
		v.Deny++
	default: // an unknown verdict counts as ask, like the hook treats it
		v.Ask++
	}
}
