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
	// Digest is the weekly digest of the channel.
	Digest NotifyDigest `json:"digest"`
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
