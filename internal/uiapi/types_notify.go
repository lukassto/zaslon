package uiapi

// NotifyCred points at a secret without holding it: a keychain entry name or a
// file path. The dashboard never reads, shows or writes the secret itself.
type NotifyCred struct {
	// Kind is none, keychain or file.
	Kind string `json:"kind"`
	// Ref is the entry name or the path, empty for none.
	Ref string `json:"ref"`
}

// NotifyLast is the result of the last send of a channel.
type NotifyLast struct {
	// At is empty when the channel was never tried.
	At string `json:"at"`
	OK bool   `json:"ok"`
	// Reason is the failure kind of notify, for example forbidden, empty on success.
	Reason string `json:"reason"`
}

// NotifyChannel is one channel of notify.yml.
type NotifyChannel struct {
	Name      string     `json:"name"`
	Type      string     `json:"type"`
	Enabled   bool       `json:"enabled"`
	URL       NotifyCred `json:"url"`
	Token     NotifyCred `json:"token"`
	AllowHTTP bool       `json:"allow_http"`
	Server    string     `json:"server"`
	Topic     string     `json:"topic"`
	ChatID    string     `json:"chat_id"`
	Command   string     `json:"command"`
}

// NotifyChannelState is what the guard knows about a saved channel.
type NotifyChannelState struct {
	Name string `json:"name"`
	// Paused is set after a permanent failure, until a test succeeds.
	Paused bool       `json:"paused"`
	Last   NotifyLast `json:"last"`
}

// NotifyRoute says where one kind of event goes.
type NotifyRoute struct {
	Kind string   `json:"kind"`
	To   []string `json:"to"`
	// LeadSeconds is for release_expiring, 0 for the default.
	LeadSeconds int `json:"lead_seconds"`
	// MinWaitSeconds is for ask_waiting, 0 for none.
	MinWaitSeconds int `json:"min_wait_seconds"`
}

// NotifyQuiet is the quiet hours.
type NotifyQuiet struct {
	Enabled bool     `json:"enabled"`
	From    string   `json:"from"`
	To      string   `json:"to"`
	Allow   []string `json:"allow"`
}

// NotifyRate caps the sends per channel.
type NotifyRate struct {
	Max        int `json:"max"`
	PerSeconds int `json:"per_seconds"`
}

// NotifyType lists the settings a channel type takes.
type NotifyType struct {
	Type     string   `json:"type"`
	Required []string `json:"required"`
	Optional []string `json:"optional"`
}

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
	Hash     string               `json:"hash"`
	State    []NotifyChannelState `json:"state"`
	Kinds    []string             `json:"kinds"`
	Types    []NotifyType         `json:"types"`
	Bounds   NotifyBounds         `json:"bounds"`
	Queued   int                  `json:"queued"`
	LastRun  string               `json:"last_flush"`
	Dropped  int                  `json:"dropped"`
	Service  string               `json:"keychain_service"`
}

// NotifySave replaces the settings. BaseHash is the hash that Notify returned.
type NotifySave struct {
	NotifyDoc
	BaseHash string `json:"base_hash"`
}

// NotifyTestRequest names the channel to test.
type NotifyTestRequest struct {
	Channel string `json:"channel"`
}

// NotifyTestResult is the answer of a test send. Message is a fixed sentence
// about the failure kind and never holds an address, a header or a body.
type NotifyTestResult struct {
	OK      bool   `json:"ok"`
	Message string `json:"message"`
}
