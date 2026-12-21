package conf

// Shape is the [shape] table.
type Shape struct {
	BashTool             string            `toml:"bash_tool"`
	MCPPrefix            string            `toml:"mcp_prefix"`
	SubcommandTools      []string          `toml:"subcommand_tools"`
	BlockedSubcommands   []string          `toml:"blocked_subcommands"`
	UnwindowablePrograms []string          `toml:"unwindowable_programs"`
	DangerousArgs        []string          `toml:"dangerous_args"`
	DangerousArgPrefixes []string          `toml:"dangerous_arg_prefixes"`
	CreateTools          []string          `toml:"create_tools"`
	PathTools            map[string]string `toml:"path_tools"`
}

// Headline is the [headline] table.
type Headline struct {
	ShellPrograms    []string       `toml:"shell_programs"`
	OptionTakesValue []string       `toml:"option_takes_value"`
	PipeShellRank    int            `toml:"pipe_shell_rank"`
	Danger           map[string]int `toml:"danger"`
}

// HostMatch is one test of a host row against the hook environment: Var equals
// Equals, starts with Prefix, or (Set) is not empty. Exactly one of the three is given.
type HostMatch struct {
	Var    string `toml:"var"`
	Equals string `toml:"equals"`
	Prefix string `toml:"prefix"`
	Set    bool   `toml:"set"`
}

// HostApp is one app that can run Claude Code: how it is recognised, how it is
// named and which actions the reminder may offer for it, best first.
type HostApp struct {
	Name     string      `toml:"name"`
	Rank     int         `toml:"rank"`
	BundleID string      `toml:"bundle_id"`
	Scheme   string      `toml:"scheme"`
	Strict   bool        `toml:"strict_bundle"`
	Match    []HostMatch `toml:"match"`
	Actions  []string    `toml:"actions"`
}

// HostAction is a recipe the window may run after a click: argument lists that are
// executed one after the other without a shell. Placeholders in braces are filled by
// the hook from validated values only (see [Placeholders]).
type HostAction struct {
	Label    string     `toml:"label"`
	Programs []string   `toml:"programs"`
	Steps    [][]string `toml:"steps"`
}

// Hosts is the [hosts] table: the apps that run Claude Code and what the
// reminder can do for each.
type Hosts struct {
	BundleEnv       string                `toml:"bundle_env"`
	ProjectDirEnv   string                `toml:"project_dir_env"`
	PaneEnv         string                `toml:"pane_env"`
	ItermEnv        string                `toml:"iterm_env"`
	EnvPass         []string              `toml:"env_pass"`
	ActionTimeoutMS int                   `toml:"action_timeout_ms"`
	Apps            map[string]HostApp    `toml:"apps"`
	Actions         map[string]HostAction `toml:"actions"`
}

// Learn is the [learn] table.
type Learn struct {
	Enabled        bool     `toml:"enabled"`
	MatchTimeoutMS int      `toml:"match_timeout_ms"`
	ApplyTimeoutMS int      `toml:"apply_timeout_ms"`
	EnvPass        []string `toml:"env_pass"`
}

// Config is the whole configuration.
type Config struct {
	Popup       Popup       `toml:"popup"`
	Diagnostics Diagnostics `toml:"diagnostics"`
	Display     Display     `toml:"display"`
	Windows     Windows     `toml:"windows"`
	Shape       Shape       `toml:"shape"`
	Headline    Headline    `toml:"headline"`
	Hosts       Hosts       `toml:"hosts"`
	Learn       Learn       `toml:"learn"`
}
