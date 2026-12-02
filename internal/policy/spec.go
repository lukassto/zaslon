package policy

// Examples are inline test inputs of a rule. A match example must make the
// rule fire, a not_match example must not. An input is a shell command line,
// or "Tool:input" for a file or URL tool, for example "Write:/home/u/.bashrc".
// A part of the form "<<N*text>>" stands for text repeated N times, so size
// limits can be exercised.
type Examples struct {
	Match    []string `yaml:"match"`
	NotMatch []string `yaml:"not_match"`
}

// CondValue is the value of a context condition. YAML writes it as a bool
// (true), a number or a comparison (">0"), the schema allows all three.
type CondValue string

// RuleSpec is the data form of one rule, in a pack or in a policy file. Which
// fields apply depends on Kind, a field a kind does not use must stay empty.
type RuleSpec struct {
	ID      string  `yaml:"id"`
	Kind    string  `yaml:"kind"`
	Verdict Verdict `yaml:"verdict"`
	// Caps are the capabilities the rule observes, used for taint gating.
	Caps []string `yaml:"caps"`
	// Locked rules cannot be overridden by an allow of a user policy.
	Locked      bool   `yaml:"locked"`
	Reason      string `yaml:"reason"`
	Intent      string `yaml:"intent"`
	Alternative string `yaml:"alternative"`
	// Message is the one-line cause shown to the agent in place of Reason.
	// FixSuggestion is a concrete, safer step shown to the agent in place of
	// Alternative. Both are optional and use the placeholders of Reason.
	Message       string `yaml:"message"`
	FixSuggestion string `yaml:"fix_suggestion"`
	// Blast names the measurement the app layer may run when this rule asks
	// or denies, see internal/blast. Empty means none.
	Blast string `yaml:"blast"`

	Tools    []string `yaml:"tools"`
	Commands []string `yaml:"commands"`
	Wrappers []string `yaml:"wrappers_any"`
	// CommandsNone exempts commands that do nothing, such as true, so a rule
	// about a wrapper does not stop a probe of the wrapper itself.
	CommandsNone []string `yaml:"commands_none"`
	// ArgsNotExact exempts a command run without wrapper whose arguments equal
	// one of these space-joined vectors, for example "-n -v" for a sudo probe.
	ArgsNotExact []string `yaml:"args_not_exact"`

	Words          []string `yaml:"words"`
	VerbAny        []string `yaml:"verb_any"`
	ValueFlags     []string `yaml:"value_flags"`
	SingleDashLong bool     `yaml:"single_dash_long"`
	FlagsAny       []string `yaml:"flags_any"`
	FlagsAll       []string `yaml:"flags_all"`
	FlagsNone      []string `yaml:"flags_none"`
	FlagValuesAny  []string `yaml:"flag_values_any"`
	FlagValuesNone []string `yaml:"flag_values_none"`
	// CaseInsensitive makes word, flag value and operand patterns ignore case.
	CaseInsensitive bool     `yaml:"case_insensitive"`
	OperandsAny     []string `yaml:"operands_any"`
	OperandsNone    []string `yaml:"operands_none"`
	OperandsMax     *int     `yaml:"operands_max"`
	// OperandLastAny matches the last positional argument, which is the
	// destination of cp-like commands (`aws s3 cp ./dir s3://bucket/`).
	OperandLastAny []string `yaml:"operand_last_any"`
	// StdinAny matches the body of a heredoc or here-string given to the
	// command, so a SQL client fed through standard input is read like the
	// same statement given with -c.
	StdinAny []string `yaml:"stdin_any"`
	// AssignsAny matches the NAME=value words that precede a command or that
	// are given to env or sudo, as written.
	AssignsAny     []string `yaml:"assigns_any"`
	DynamicOperand bool     `yaml:"dynamic_operand"`
	TargetClassAny []string `yaml:"target_class_any"`

	HostsAny   []string `yaml:"hosts_any"`
	HostsOther []string `yaml:"hosts_other_than"`
	BareHosts  bool     `yaml:"bare_hosts"`
	// NoHostIsRemote makes hosts_other_than match when no host can be found.
	NoHostIsRemote bool `yaml:"no_host_is_remote"`

	PathsAny  []string `yaml:"paths_any"`
	PathsNone []string `yaml:"paths_none"`
	// Access is "read", "write" or "any" and selects which accesses a path
	// matcher considers. Empty means "any".
	Access string `yaml:"access"`

	// Exact is the full argument vector of an allow rule, command word first.
	Exact []string `yaml:"exact"`
	// Expires is an optional RFC 3339 date after which an allow stops applying.
	Expires string `yaml:"expires"`

	// Sources and Sinks serve the pipeline kinds, Patterns the interpreter
	// kind, Check the fail-closed kind.
	Sources        []string `yaml:"sources"`
	Sinks          []string `yaml:"sinks"`
	SinkNoOperands bool     `yaml:"sink_no_operands"`
	Patterns       []string `yaml:"patterns"`
	Check          string   `yaml:"check"`
	// CategoriesAny limits a credential path rule to hits of these catalogue
	// categories or catalogue rule ids, so a deny can cover private keys and cloud credentials
	// while a project .env stays an ask.
	CategoriesAny []string `yaml:"categories_any"`

	// Redirect, set on a built-in rule only, says how the host may run a
	// reversible form of the command instead. See [RedirectSpec].
	Redirect RedirectSpec `yaml:"redirect"`
	// Context lists conditions on context facts, all of which must hold, for
	// example branch_protected: true or dirty_files: ">0". EscalateTo and
	// RelaxTo say what the verdict becomes then. See docs/reference/policy.md.
	Context    map[string]CondValue `yaml:"context"`
	EscalateTo Verdict              `yaml:"escalate_to"`
	RelaxTo    Verdict              `yaml:"relax_to"`
	// ContextOnly makes an escalating rule match only when its conditions hold.
	ContextOnly bool `yaml:"context_only"`
	// ContextScope is "cwd" (default) or "paths": the paths the command writes.
	ContextScope string `yaml:"context_scope"`

	Examples Examples `yaml:"examples"`
}

// PackFile is one embedded rule pack. Its rule ids must start with "<Pack>.".
type PackFile struct {
	Version int                 `yaml:"version"`
	Pack    string              `yaml:"pack"`
	Lists   map[string][]string `yaml:"lists"`
	Rules   []RuleSpec          `yaml:"rules"`
}

// File is a user or project policy file.
type File struct {
	Version int                 `yaml:"version"`
	Lists   map[string][]string `yaml:"lists"`
	Rules   []RuleSpec          `yaml:"rules"`
	// Monitor lists rule ids or packs ("git.*") that are observed only, see
	// [Engine.MonitorRules].
	Monitor []string `yaml:"monitor"`
}

// ListsFile holds the lists shared by all packs, referenced as "@name".
type ListsFile struct {
	Version int                 `yaml:"version"`
	Lists   map[string][]string `yaml:"lists"`
}
