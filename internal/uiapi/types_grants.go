package uiapi

// GrantItem is one scoped grant as the Grants tab shows it.
type GrantItem struct {
	// ID is the whole id. A client shows a short form and copies this one.
	ID string `json:"id"`
	// Scope is the folder with the home directory written as ~, ScopeDir the
	// absolute path.
	Scope    string   `json:"scope"`
	ScopeDir string   `json:"scope_dir"`
	Globs    []string `json:"globs"`
	// Lowers says what the grant lowers in plain kinds: "config" for the config
	// files of tools and "instructions" for the instruction files of a project.
	Lowers []string `json:"lowers"`
	// Rules are the ids of the rules it lowers, for a tooltip.
	Rules   []string `json:"rules"`
	Created string   `json:"created"`
	// Expires is empty for a forever grant.
	Expires string `json:"expires"`
	Forever bool   `json:"forever"`
	// State is active or expired.
	State string `json:"state"`
	// LastUsed is empty for a grant that was never used.
	LastUsed string `json:"last_used"`
	Uses     int    `json:"uses"`
	// TotalSeconds is the lifetime from creation to the end, 0 for forever.
	TotalSeconds int `json:"total_seconds"`
}

// GrantLimits are the bounds of a lifetime, in seconds.
type GrantLimits struct {
	DefaultSeconds int `json:"default_seconds"`
	MinSeconds     int `json:"min_seconds"`
	MaxSeconds     int `json:"max_seconds"`
}

// GrantList is the Grants tab.
type GrantList struct {
	// Items are the grants in force, the soonest end first and forever ones last.
	Items []GrantItem `json:"items"`
	// Expired are the ended grants that the file still holds, newest first.
	Expired []GrantItem `json:"expired"`
	// Problem is empty, unreadable or corrupt. The hook counts every grant as
	// absent then, and the tab says so instead of a list.
	Problem string      `json:"problem"`
	Limits  GrantLimits `json:"limits"`
	// SuggestScopes are folders of earlier grants, newest first.
	SuggestScopes []string `json:"suggest_scopes"`
}

// GrantCheck is the body of a check of a grant before it is made.
type GrantCheck struct {
	Under      string   `json:"under"`
	Globs      []string `json:"globs"`
	ForSeconds int      `json:"for_seconds"`
	Forever    bool     `json:"forever"`
}

// GrantScopeCheck is what the server says about the folder.
type GrantScopeCheck struct {
	Display string `json:"display"`
	Dir     string `json:"dir"`
	// Reason is empty, or the code of the refusal: empty, relative, escape,
	// missing, root, home or protected.
	Reason string `json:"reason"`
	// Projects counts the folders below it that are git projects. Wide is set
	// when there are several, because a grant there covers all of them.
	Projects int  `json:"projects"`
	Wide     bool `json:"wide"`
}

// GrantGlobCheck is what the server says about one glob.
type GrantGlobCheck struct {
	Glob string `json:"glob"`
	// Reason is empty, or the code of the refusal: empty, too_long, relative,
	// escape, syntax or duplicate.
	Reason string `json:"reason"`
}

// GrantCheckResult is the answer to a check. It writes nothing. OK is false
// while any refusal is set. Broad is a warning and never makes OK false.
type GrantCheckResult struct {
	OK    bool             `json:"ok"`
	Scope GrantScopeCheck  `json:"scope"`
	Globs []GrantGlobCheck `json:"globs"`
	// GlobsIssue is none (no glob given) or count (too many), otherwise empty.
	GlobsIssue string `json:"globs_issue"`
	// Broad are the globs that name no file, like * or *.md.
	Broad          []string `json:"broad"`
	LifetimeReason string   `json:"lifetime_reason"`
	Expires        string   `json:"expires"`
	Forever        bool     `json:"forever"`
	Lowers         []string `json:"lowers"`
	Rules          []string `json:"rules"`
}
