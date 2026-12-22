package uiapi

// GrantAdd is the body of a new grant. A forever grant needs ConfirmForever
// (the first question) and Confirm, the folder typed out again (the second):
// the server asks the same two questions as the command line and refuses the
// grant when either answer is missing.
type GrantAdd struct {
	Under          string   `json:"under"`
	Globs          []string `json:"globs"`
	ForSeconds     int      `json:"for_seconds"`
	Forever        bool     `json:"forever"`
	ConfirmForever bool     `json:"confirm_forever"`
	Confirm        string   `json:"confirm"`
}

// GrantExtend is the body of an extension.
type GrantExtend struct {
	ID         string `json:"id"`
	AddSeconds int    `json:"add_seconds"`
}

// GrantRef names one grant.
type GrantRef struct {
	ID string `json:"id"`
}

// GrantResult is the answer to a new or an extended grant.
type GrantResult struct {
	Grant        GrantItem `json:"grant"`
	GraceExpires *string   `json:"grace_expires"`
}

// GrantRevoked is the answer to a revocation.
type GrantRevoked struct {
	Revoked      string  `json:"revoked"`
	GraceExpires *string `json:"grace_expires"`
}
