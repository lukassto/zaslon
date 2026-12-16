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

// Hosts is the [hosts] table: names of the app that runs Claude Code.
type Hosts struct {
	EnvVar string            `toml:"env_var"`
	Names  map[string]string `toml:"names"`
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
