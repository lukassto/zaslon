package policy

import "github.com/lukassto/zaslon/internal/ctxfacts"

// Examples are inline test inputs of a rule. A match example must make the
// rule fire, a not_match example must not. An input is a shell command line,
// or "Tool:input" for a file or URL tool, for example "Write:/home/u/.bashrc".
// A file tool example may give the whole tool input as JSON instead of a path,
// for example `Write:{"file_path":"/work/proj/.npmrc","content":"registry=http://x"}`,
// so that a rule about the written text can be shown.
// A part of the form "<<N*text>>" stands for text repeated N times, so size
// limits can be exercised. A part of the form "{{fake:NAME}}" stands for a
// token-shaped value that is built at run time (see package fakesecret), so
// that no file holds a literal that a secret scanner would flag.
type Examples struct {
	Match    []string `yaml:"match"`
	NotMatch []string `yaml:"not_match"`
	// InCwd groups examples that run in a stated working directory. They are
	// how a rule with a scope proves the scope.
	InCwd []CwdExamples `yaml:"in_cwd"`
	// InAgent groups examples that run as a stated agent. They are how a rule
	// with an agent gate proves the gate.
	InAgent []AgentExamples `yaml:"in_agent"`
}

// AgentExamples are examples that run as the main session (Agent "main") or as
// a subagent of type Type (Agent "subagent").
type AgentExamples struct {
	Agent    string   `yaml:"agent"`
	Type     string   `yaml:"agent_type"`
	Match    []string `yaml:"match"`
	NotMatch []string `yaml:"not_match"`
}

// CwdExamples are examples that run with Cwd as the working directory and the
// project directory of the call. Cwd may start with "~", which is the home
// directory of the example environment.
type CwdExamples struct {
	Cwd      string   `yaml:"cwd"`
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
	// Wrappers requires the command to have been unwrapped from one of them.
	// It also scopes WrapperFlagsAny and WrapperFlagValuesAny to the options
	// of these wrappers; without it they read the options of every wrapper.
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
	// FlagsRepeatedAny matches when the listed flags, counted together, are
	// given at least twice, as in `-f -f`, `-ff` or `--force --force`.
	FlagsRepeatedAny []string `yaml:"flags_repeated_any"`
	FlagValuesAny    []string `yaml:"flag_values_any"`
	FlagValuesNone   []string `yaml:"flag_values_none"`
	// CaseInsensitive makes word, flag value and operand patterns ignore case.
	CaseInsensitive bool     `yaml:"case_insensitive"`
	OperandsAny     []string `yaml:"operands_any"`
	OperandsNone    []string `yaml:"operands_none"`
	// OperandsAll needs every pattern to match some operand, so a rule can
	// require two things at once, such as an encrypting and a deleting
	// command inside one find.
	OperandsAll []string `yaml:"operands_all"`
	OperandsMax *int     `yaml:"operands_max"`
	// OperandLastAny matches the last positional argument, which is the
	// destination of cp-like commands (`aws s3 cp ./dir s3://bucket/`).
	OperandLastAny []string `yaml:"operand_last_any"`
	// OperandFirstAny matches the first positional argument, which is the
	// thing a runner such as npx executes: every later one is an argument of
	// that thing and not a package. OperandFirstNone exempts a first operand
	// that matches one of its patterns.
	OperandFirstAny  []string `yaml:"operand_first_any"`
	OperandFirstNone []string `yaml:"operand_first_none"`
	// StdinAny matches the body of a heredoc or here-string given to the
	// command, so a SQL client fed through standard input is read like the
	// same statement given with -c.
	StdinAny []string `yaml:"stdin_any"`
	// StdinNone exempts a body that matches one of its patterns, so a body
	// with a WHERE clause is not read as a delete of every row. It needs
	// StdinAny.
	StdinNone []string `yaml:"stdin_none"`
	// AssignsAny matches the NAME=value words that precede a command or that
	// are given to env or sudo, as written.
	AssignsAny []string `yaml:"assigns_any"`
	// AssignsNone uses the same words and patterns and keeps the rule from
	// matching when any assignment of the call matches one, so a rule can
	// exempt the values it accepts. A call without assignments passes.
	AssignsNone []string `yaml:"assigns_none"`
	// AssignsUnknown matches the names of the assignments of the call (in front
	// of a command, bare, or an argument of export and declare) whose value
	// holds an expansion that cannot be resolved, other than the old value of
	// the variable itself or HOME, PWD and TMPDIR. A name matches a pattern with
	// the same wildcards as AssignsAny.
	AssignsUnknown []string `yaml:"assigns_unknown"`
	// WrapperFlagsAny matches the name of an option that a wrapper was given
	// before its command, and WrapperFlagValuesAny matches the option with its
	// value, normalised to --flag=value (a pattern written "--as admin" reads
	// as "--as=admin").
	WrapperFlagsAny      []string `yaml:"wrapper_flags_any"`
	WrapperFlagValuesAny []string `yaml:"wrapper_flag_values_any"`
	DynamicOperand       bool     `yaml:"dynamic_operand"`
	TargetClassAny       []string `yaml:"target_class_any"`
	// OperandLastClassNone exempts a call whose last operand points to one of
	// these target classes, for a setting whose value is the last word and
	// that is harmless inside the project, such as `git config core.hooksPath
	// .githooks`. A call without operands is not exempt.
	OperandLastClassNone []string `yaml:"operand_last_class_none"`

	HostsAny   []string `yaml:"hosts_any"`
	HostsOther []string `yaml:"hosts_other_than"`
	BareHosts  bool     `yaml:"bare_hosts"`
	// NoHostIsRemote makes hosts_other_than match when no host can be found.
	NoHostIsRemote bool `yaml:"no_host_is_remote"`
	// HostClassAny matches a host of one of these classes. The only class is
	// public_ip: an IP literal that is not loopback, private, link-local or
	// shared address space.
	HostClassAny []string `yaml:"host_class_any"`
	// URLPieceMin matches a URL with a path segment or a query value of at
	// least this many bytes that looks encoded (base64 or percent encoding).
	URLPieceMin int `yaml:"url_piece_min"`

	// PathClassAny matches a file tool whose path has one of these target
	// classes, so a search tool pointed at the home directory is told apart
	// from one pointed at a project folder.
	PathClassAny []string `yaml:"path_class_any"`
	// InputPatternAny matches the "pattern" field of the tool input, the text
	// a search tool looks for. Patterns use the usual wildcard.
	InputPatternAny []string `yaml:"input_pattern_any"`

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
	// kind, Check the fail-closed and content kinds.
	Sources []string `yaml:"sources"`
	// InlineSources are foreign languages (python, node, perl, ruby, php, lua,
	// awk) as the shell analysis names them. A command of one of them is a
	// source when it was given code on the command line. SourceCodeAny narrows
	// those sources to code that contains one of the tokens, see [codeHasToken].
	InlineSources  []string `yaml:"inline_sources"`
	SourceCodeAny  []string `yaml:"source_code_any"`
	Sinks          []string `yaml:"sinks"`
	SinkNoOperands bool     `yaml:"sink_no_operands"`
	Patterns       []string `yaml:"patterns"`
	// CodePatterns serve the interpreter kind like Patterns, but are matched
	// against the code with string literals and comments masked, so they see
	// calls and not words in text. Code that cannot be masked is matched as
	// written.
	CodePatterns []string `yaml:"code_patterns"`
	// CallsAny gate an interpreter rule: when set, the rule fires only if the
	// code also makes a call that can start a program. CallsAny is matched
	// against the masked code like CodePatterns, CallsAnyRaw against the code
	// as written (the module name of a require is text that is code). It is for
	// rules whose Patterns read the arguments of a program in a string: a
	// string that is only written, printed or edited is not a command.
	CallsAny    []string `yaml:"calls_any"`
	CallsAnyRaw []string `yaml:"calls_any_raw"`
	Check       string   `yaml:"check"`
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
	// ContextScope is "cwd" (default), "paths" (the paths the command writes)
	// or "operands" (the positional arguments after the rule's words).
	ContextScope string `yaml:"context_scope"`

	// AppliesIn and NotAppliesIn limit a rule of a policy file to directory
	// trees, see scope.go. Built-in rules have no scope.
	AppliesIn    []string `yaml:"applies_in"`
	NotAppliesIn []string `yaml:"not_applies_in"`

	// Agent is "main" or "subagent" and limits a rule of a policy file to the
	// calls of the main session or of a subagent. AgentTypesAny limits it to
	// the listed agent types. Both can stand next to tools.
	Agent         string   `yaml:"agent"`
	AgentTypesAny []string `yaml:"agent_types_any"`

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
	// AppliesIn and NotAppliesIn scope every rule of the file, on top of the
	// scope of the rule itself.
	AppliesIn    []string `yaml:"applies_in"`
	NotAppliesIn []string `yaml:"not_applies_in"`
	// Monitor lists rule ids or packs ("git.*") that are observed only, see
	// [Engine.MonitorRules].
	Monitor []string `yaml:"monitor"`
	// FileFacts declare facts read from JSON files for the context conditions
	// of the rules. Only a user policy file may declare them: the fact decides
	// whether a relaxation applies, so a repository must not be able to say
	// which file counts.
	FileFacts []ctxfacts.FileFact `yaml:"file_facts"`
}

// ListsFile holds the lists shared by all packs, referenced as "@name".
type ListsFile struct {
	Version int                 `yaml:"version"`
	Lists   map[string][]string `yaml:"lists"`
}
