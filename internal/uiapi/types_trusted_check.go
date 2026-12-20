package uiapi

// TrustedHostCheck is the body of a check of a pattern before it is added.
type TrustedHostCheck struct {
	Pattern string `json:"pattern"`
}

// TrustedHostCheckResult is what the server says about a pattern, with the
// rules of the hook: a pattern the hook would refuse is refused here, never
// decided by the page.
type TrustedHostCheckResult struct {
	// State is ok, warn (a duplicate or a pattern that is already covered) or bad.
	State string `json:"state"`
	// Issue is empty for ok, otherwise duplicate, covered or refused.
	Issue string `json:"issue"`
	// Detail names what refused it, or the pattern that covers it. It holds no
	// text from outside the pattern itself.
	Detail    string `json:"detail"`
	Canonical string `json:"canonical"`
	Type      string `json:"type"`
	Addresses int    `json:"addresses"`
	First     string `json:"first"`
	Last      string `json:"last"`
	Domain    string `json:"domain"`
}

// TrustedHostAdd is the body of a new trusted host. Confirm must be the
// canonical pattern again: the person types it a second time before the
// guard trusts a server.
type TrustedHostAdd struct {
	Pattern string `json:"pattern"`
	Note    string `json:"note"`
	Confirm string `json:"confirm"`
}

// TrustedHostRef names one entry for a removal.
type TrustedHostRef struct {
	Pattern string `json:"pattern"`
}
