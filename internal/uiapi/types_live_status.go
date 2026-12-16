package uiapi

// LiveStatus is the data of a status event of the live feed.
type LiveStatus struct {
	Index IndexStatus `json:"index"`
}

// LogoResult is the answer to a logo upload.
type LogoResult struct {
	DataURL string `json:"data_url"`
	Note    string `json:"note"`
}

// ThemePreset is a preset the server knows.
type ThemePreset struct {
	ID    string   `json:"id"`
	Label string   `json:"label"`
	Modes []string `json:"modes"`
}

// ThemePresets lists the presets.
type ThemePresets struct {
	Presets []ThemePreset `json:"presets"`
}

// CreateApproval is the body of a typed approval.
type CreateApproval struct {
	Command        string `json:"command,omitempty"`
	Shape          string `json:"shape,omitempty"`
	Rule           string `json:"rule,omitempty"`
	Pack           string `json:"pack,omitempty"`
	Project        string `json:"project,omitempty"`
	Remote         bool   `json:"remote,omitempty"`
	ExpiresSeconds int    `json:"expires_seconds"`
}

// ReleasePreview says which past calls a release would lower.
type ReleasePreview struct {
	SinceDays  int     `json:"since_days"`
	Calls      int     `json:"calls"`
	WouldLower int     `json:"would_lower"`
	Examples   []Event `json:"examples"`
}

// LearnReplay is the same for a suggestion.
type LearnReplay = ReleasePreview

// PolicyVersion is one saved version of the policy file.
type PolicyVersion struct {
	ID   string `json:"id"`
	Time string `json:"time"`
	Hash string `json:"hash"`
	Size int    `json:"size"`
}
