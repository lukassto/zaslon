package shell

const fileCommands = "commands.yml"

// commandsFile is the data form of data/commands.yml.
type commandsFile struct {
	Followers         map[string][]string `yaml:"followers"`
	SubscriptBuiltins []string            `yaml:"subscript_builtins"`
	Shell             optsEntry           `yaml:"shell"`
	SSH               optsEntry           `yaml:"ssh"`
	Container         containerEntry      `yaml:"container"`
	Docker            dockerEntry         `yaml:"docker"`
	Kube              kubeEntry           `yaml:"kube"`
	Find              findEntry           `yaml:"find"`
	Watch             watchEntry          `yaml:"watch"`
	Su                suEntry             `yaml:"su"`
}

type optsEntry struct {
	OptsWithArg []string `yaml:"opts_with_arg"`
}

type containerEntry struct {
	ExecSubcommands   []string `yaml:"exec_subcommands"`
	NestedSubcommands []string `yaml:"nested_subcommands"`
	ComposeSubcommand string   `yaml:"compose_subcommand"`
}

type dockerEntry struct {
	GlobalOpts        []string `yaml:"global_opts"`
	ComposeGlobalOpts []string `yaml:"compose_global_opts"`
	RunOpts           []string `yaml:"run_opts"`
	EntrypointOpt     string   `yaml:"entrypoint_opt"`
}

type kubeEntry struct {
	GlobalOpts []string `yaml:"global_opts"`
	ExecOpts   []string `yaml:"exec_opts"`
}

type findEntry struct {
	ExecFlags   []string `yaml:"exec_flags"`
	Terminators []string `yaml:"terminators"`
}

type watchEntry struct {
	OptsWithArg []string `yaml:"opts_with_arg"`
	ExecFlags   []string `yaml:"exec_flags"`
}

type suEntry struct {
	CommandFlags []string `yaml:"command_flags"`
}
