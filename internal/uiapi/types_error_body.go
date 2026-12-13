package uiapi

// Verdict values of an event.
const (
	VerdictAllow = "allow"
	VerdictAsk   = "ask"
	VerdictDeny  = "deny"
)

// ErrorBody is the body of every failure.
type ErrorBody struct {
	Error ErrorDetail `json:"error"`
}

// ErrorDetail is a stable code and a message for a person.
type ErrorDetail struct {
	Code    string         `json:"code"`
	Message string         `json:"message"`
	Details map[string]any `json:"details,omitempty"`
}

// Count is one facet value.
type Count struct {
	Value string `json:"value"`
	Count int    `json:"count"`
}

// Bucket is one slice of a breakdown. Other is true for the rolled-up rest.
type Bucket struct {
	Key   string  `json:"key"`
	Count int     `json:"count"`
	Share float64 `json:"share"`
	Other bool    `json:"other"`
}

// Breakdown is the top buckets of one dimension plus an Other bucket.
type Breakdown struct {
	Dimension string   `json:"dimension"`
	Total     int      `json:"total"`
	Buckets   []Bucket `json:"buckets"`
}

// IndexStatus says how far the search index follows the audit log.
type IndexStatus struct {
	State        string  `json:"state"`
	Entries      int     `json:"entries"`
	IndexedUntil *string `json:"indexed_until"`
	ChainOK      *bool   `json:"chain_ok"`
	Message      string  `json:"message"`
}

// SessionInfo is the state of the server for the page.
type SessionInfo struct {
	Version            string      `json:"version"`
	API                int         `json:"api"`
	ReadOnly           bool        `json:"read_only"`
	ChangesEnabled     bool        `json:"changes_enabled"`
	GraceExpires       *string     `json:"grace_expires"`
	Started            string      `json:"started"`
	IdleTimeoutSeconds int         `json:"idle_timeout_seconds"`
	Index              IndexStatus `json:"index"`
	Origin             string      `json:"origin"`
}
