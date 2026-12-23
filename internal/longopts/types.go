package longopts

// indexDoc is the decoded form of tools.yml.
type indexDoc struct {
	Version int         `yaml:"version"`
	Tools   []toolEntry `yaml:"tools"`
}

// toolEntry is one line of the index: tools that share a parser and a table.
type toolEntry struct {
	Names       []string `yaml:"names"`
	Abbreviates *bool    `yaml:"abbreviates"`
	// Table is the file of the long options. It is needed when the tools
	// abbreviate and not allowed when they do not.
	Table string `yaml:"table"`
	// Evidence says how the entry was verified.
	Evidence string `yaml:"evidence"`
}

// tableDoc is the decoded form of a table file.
type tableDoc struct {
	Version int `yaml:"version"`
	// GlobalValueOptions are the options that stand before the command word
	// of a tool with commands and take the next word as their value. They
	// are read to find the command, they are never expanded.
	GlobalValueOptions []string `yaml:"global_value_options"`
	// Common are the long options of every command. For a tool without
	// commands they are all its options.
	Common []string `yaml:"common"`
	// Commands maps a command word to the long options of that command, in
	// addition to Common.
	Commands map[string][]string `yaml:"commands"`
	// CommandsDir names a directory of the data directory with one file per
	// command (<command>.yml, see commandDoc), for a tool with so many
	// commands that reading them all would cost more than the check is worth.
	// It is read like Commands, one file at a time, when the command is met.
	CommandsDir string `yaml:"commands_dir"`
}

// commandDoc is the decoded form of the file of one command.
type commandDoc struct {
	Version int      `yaml:"version"`
	Options []string `yaml:"options"`
}
