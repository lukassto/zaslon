package uiapi

// Layer is one layer of the rules that was asked.
type Layer struct {
	Name    string `json:"name"`
	Verdict string `json:"verdict"`
	Rule    string `json:"rule"`
	Decided bool   `json:"decided"`
}

// ReplayDiffRequest asks for a replay of recent sessions.
type ReplayDiffRequest struct {
	Text      string `json:"text"`
	SinceDays int    `json:"since_days,omitempty"`
}

// VerdictCounts counts verdicts.
type VerdictCounts struct {
	Allow int `json:"allow"`
	Ask   int `json:"ask"`
	Deny  int `json:"deny"`
}

// ReplayExample is one call that a draft decides differently.
type ReplayExample struct {
	Shape string `json:"shape"`
	From  string `json:"from"`
	To    string `json:"to"`
	Rule  string `json:"rule"`
}

// ReplayDiff compares the current rules with a draft.
type ReplayDiff struct {
	SinceDays int             `json:"since_days"`
	Calls     int             `json:"calls"`
	Current   VerdictCounts   `json:"current"`
	Draft     VerdictCounts   `json:"draft"`
	Changed   int             `json:"changed"`
	Examples  []ReplayExample `json:"examples"`
}

// PolicySave is the body of a save.
type PolicySave struct {
	Text     string `json:"text"`
	BaseHash string `json:"base_hash"`
}

// PolicySaved is the answer to a save.
type PolicySaved struct {
	Hash         string  `json:"hash"`
	Backup       string  `json:"backup"`
	Repinned     bool    `json:"repinned"`
	GraceExpires *string `json:"grace_expires"`
}
