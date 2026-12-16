package uiapi

// ModeTokens are the semantic tokens per mode.
type ModeTokens struct {
	Dark  map[string]string `json:"dark,omitempty"`
	Light map[string]string `json:"light,omitempty"`
}

// LogoInfo says whether a custom logo is set.
type LogoInfo struct {
	Present bool   `json:"present"`
	Name    string `json:"name"`
}

// AboutInfo is the About tab.
type AboutInfo struct {
	Version   string `json:"version"`
	StateDir  string `json:"state_dir"`
	AuditFile string `json:"audit_file"`
	// ConfigDir and PolicyFile are the places of the guard's config and the
	// user policy, so the About tab names them without a second source.
	ConfigDir  string `json:"config_dir"`
	PolicyFile string `json:"policy_file"`
}

// Settings is the settings page.
type Settings struct {
	IdleTimeoutMinutes int                     `json:"idle_timeout_minutes"`
	LogLevel           string                  `json:"log_level"`
	Language           string                  `json:"language"`
	DefaultRangeDays   int                     `json:"default_range_days"`
	Theme              Theme                   `json:"theme"`
	Logo               LogoInfo                `json:"logo"`
	About              AboutInfo               `json:"about"`
	Fields             map[string]SettingValue `json:"fields"`
}

// SettingValue is a setting of the guard with where it comes from.
type SettingValue struct {
	Value    any    `json:"value"`
	Source   string `json:"source"`
	Writable bool   `json:"writable"`
}

// SettingsSave changes some settings. A zero member is left as it is.
type SettingsSave struct {
	IdleTimeoutMinutes int            `json:"idle_timeout_minutes,omitempty"`
	LogLevel           string         `json:"log_level,omitempty"`
	Language           string         `json:"language,omitempty"`
	DefaultRangeDays   int            `json:"default_range_days,omitempty"`
	Theme              *Theme         `json:"theme,omitempty"`
	Fields             map[string]any `json:"fields,omitempty"`
}

// LiveEvent is the data of an audit event of the live feed.
type LiveEvent struct {
	Event Event `json:"event"`
}
