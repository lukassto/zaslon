package uiapi

// NotifyBounds are the allowed ranges, in the units of the document.
type NotifyBounds struct {
	RateMax        NotifyRange `json:"rate_max"`
	MinWaitSeconds NotifyRange `json:"min_wait_seconds"`
	LeadSeconds    NotifyRange `json:"lead_seconds"`
	TimeoutMs      NotifyRange `json:"timeout_ms"`
}

// NotifyRange is an inclusive range of whole numbers.
type NotifyRange struct {
	Min int `json:"min"`
	Max int `json:"max"`
}

// NotifyDoc is the part of the settings that the dashboard can change.
type NotifyDoc struct {
	Channels      []NotifyChannel `json:"channels"`
	Routes        []NotifyRoute   `json:"routes"`
	Quiet         NotifyQuiet     `json:"quiet"`
	Rate          NotifyRate      `json:"rate_limit"`
	DedupeSeconds int             `json:"dedupe_seconds"`
	TimeoutMs     int             `json:"timeout_ms"`
}

// Notify is the notification settings with what the guard knows about them.
type Notify struct {
	NotifyDoc
	// Path is notify.yml. Present says whether the file exists.
	Path    string `json:"path"`
	Present bool   `json:"present"`
	// Problem names what is wrong with an existing file by key path, never by
	// value. A file with a problem is not edited here.
	Problem string `json:"problem"`
	// Hash identifies the file content, for the conflict check of a save.
	Hash    string               `json:"hash"`
	State   []NotifyChannelState `json:"state"`
	Kinds   []string             `json:"kinds"`
	Types   []NotifyType         `json:"types"`
	Bounds  NotifyBounds         `json:"bounds"`
	Queued  int                  `json:"queued"`
	LastRun string               `json:"last_flush"`
	Dropped int                  `json:"dropped"`
	// Weekdays are the day names a digest can use, Monday first.
	Weekdays []string `json:"weekdays"`
	Service  string   `json:"keychain_service"`
}

// NotifySave replaces the settings. BaseHash is the hash that Notify returned.
type NotifySave struct {
	NotifyDoc
	BaseHash string `json:"base_hash"`
}

// NotifyTestRequest names the channel to test.
type NotifyTestRequest struct {
	Channel string `json:"channel"`
	// Digest sends the weekly digest of this moment instead of the fixed test
	// message, like zaslon notify test CHANNEL --digest.
	Digest bool `json:"digest"`
}

// NotifyTestResult is the answer of a test send. Message is a fixed sentence
// about the failure kind and never holds an address, a header or a body.
type NotifyTestResult struct {
	OK      bool   `json:"ok"`
	Message string `json:"message"`
}
