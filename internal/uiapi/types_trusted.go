package uiapi

// TrustedHost is one entry of taint.trusted_hosts with what the dashboard
// keeps about it: the kind and size of the pattern, the person's note, when it
// was added and when it last let a fetch pass untainted.
type TrustedHost struct {
	Pattern string `json:"pattern"`
	// Type is ip, cidr, host or wildcard.
	Type string `json:"type"`
	// Addresses is the size of an IPv4 network or address, 0 for any other pattern.
	Addresses int    `json:"addresses"`
	First     string `json:"first"`
	Last      string `json:"last"`
	// Domain is the domain a wildcard covers, without the star.
	Domain string `json:"domain"`
	Note   string `json:"note"`
	// AddedAt is empty for an entry that was written outside the dashboard.
	AddedAt string `json:"added_at"`
	// LastUsed is empty when no fetch has passed because of the pattern yet.
	LastUsed string `json:"last_used"`
}

// TrustedHostList is the Trusted hosts tab.
type TrustedHostList struct {
	Items []TrustedHost `json:"items"`
	// Problem is set when the list in the config file does not parse. The hook
	// trusts no host then, and the tab says so instead of showing a list.
	Problem string `json:"problem"`
}

// TrustedHostResult is the answer to a change of the list.
type TrustedHostResult struct {
	Host         TrustedHost `json:"host"`
	GraceExpires *string     `json:"grace_expires"`
}

// TrustedHostRemoved is the answer to a removal.
type TrustedHostRemoved struct {
	Removed      string  `json:"removed"`
	GraceExpires *string `json:"grace_expires"`
}

// TrustedHostNote is the body of a note change.
type TrustedHostNote struct {
	Pattern string `json:"pattern"`
	Note    string `json:"note"`
}
