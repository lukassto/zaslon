package uiapi

// TaintSource is one reason a session counts as untrusted: the kind of
// source and its reference, a host or a command name, never an argument.
type TaintSource struct {
	Kind string `json:"kind"`
	Ref  string `json:"ref"`
}

// TaintedSession is a session whose taint state still exists, so that
// releasing it has an effect.
type TaintedSession struct {
	ID      string        `json:"id"`
	Project string        `json:"project"`
	Calls   int           `json:"calls"`
	Last    string        `json:"last"`
	TaintAt string        `json:"taint_at"`
	Sources []TaintSource `json:"sources"`
}

// TaintList is the Needs you tab: the sessions that wait for a release.
type TaintList struct {
	Items []TaintedSession `json:"items"`
}

// ReleaseSession is the body of a session release. Confirm is the word that
// the person typed.
type ReleaseSession struct {
	Confirm string `json:"confirm"`
}

// ReleaseSessionResult is the answer to a release.
type ReleaseSessionResult struct {
	Released     string  `json:"released"`
	GraceExpires *string `json:"grace_expires"`
}
