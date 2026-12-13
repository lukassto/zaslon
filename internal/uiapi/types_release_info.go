package uiapi

// ReleaseInfo is the extent of a release.
type ReleaseInfo struct {
	Scope     string `json:"scope"`
	Dir       string `json:"dir"`
	Session   string `json:"session"`
	Subagents bool   `json:"subagents"`
}

// EvidenceInfo is what a learned approval was made from.
type EvidenceInfo struct {
	Runs  int    `json:"runs"`
	Days  int    `json:"days"`
	First string `json:"first"`
	Last  string `json:"last"`
}

// ScopeInfo is the scope of a typed approval.
type ScopeInfo struct {
	Kind  string `json:"kind"`
	Value string `json:"value"`
}

// ApprovalItem is an approval, a learned approval or a release.
type ApprovalItem struct {
	ID          string        `json:"id"`
	Kind        string        `json:"kind"`
	Scope       ScopeInfo     `json:"scope"`
	Shape       string        `json:"shape"`
	Project     string        `json:"project"`
	Created     string        `json:"created"`
	Expires     string        `json:"expires"`
	SecondsLeft int           `json:"seconds_left"`
	Active      bool          `json:"active"`
	InForce     bool          `json:"in_force"`
	Suggestion  string        `json:"suggestion"`
	Release     *ReleaseInfo  `json:"release"`
	Evidence    *EvidenceInfo `json:"evidence"`
	// Lowered counts the calls the approval lowered, from the audit log. By is
	// who confirmed its creation, ui or cli, empty when the log does not say.
	Lowered int    `json:"lowered"`
	By      string `json:"by"`
}

// ApprovalHistoryItem is an approval or a release that ended. The log is the
// only record of one that was revoked, so the list is built from it.
type ApprovalHistoryItem struct {
	ID      string `json:"id"`
	Kind    string `json:"kind"`
	Title   string `json:"title"`
	Project string `json:"project"`
	// State is expired, revoked, or ended when the log does not say which.
	State   string `json:"state"`
	Lowered int    `json:"lowered"`
	By      string `json:"by"`
	Created string `json:"created"`
	// Ended is the expiry when it is known, the last use or the creation otherwise.
	Ended string `json:"ended"`
}

// ApprovalList is the approvals page.
type ApprovalList struct {
	Items   []ApprovalItem        `json:"items"`
	History []ApprovalHistoryItem `json:"history"`
}

// CreateRelease is the body of a new release.
type CreateRelease struct {
	Dir        string `json:"dir,omitempty"`
	Session    string `json:"session,omitempty"`
	ForSeconds int    `json:"for_seconds"`
	Subagents  bool   `json:"subagents"`
}

// ApprovalResult is the answer to a change that made an approval.
type ApprovalResult struct {
	Approval     ApprovalItem `json:"approval"`
	GraceExpires *string      `json:"grace_expires"`
}
