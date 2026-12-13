package policy

import (
	"bytes"
	"errors"
	"fmt"
	"io"

	"go.yaml.in/yaml/v3"

	"github.com/lukassto/zaslon/internal/ctxfacts"
)

// Config holds every tunable of the engine. The defaults come from the
// embedded data/defaults.yaml, an overlay can override single fields.
type Config struct {
	Version int      `yaml:"version"`
	Packs   []string `yaml:"packs"`
	// ShellTools are the tool names whose Command is a shell line.
	ShellTools []string `yaml:"shell_tools"`
	// ToolAliases maps a host tool to the tool whose rules also apply to it.
	// Monitor runs its command like Bash, so a rule that names Bash in `tools`
	// also judges a Monitor call.
	ToolAliases map[string]string `yaml:"tool_aliases"`
	// URLTools are the tool names whose URL field is fetched.
	URLTools []string `yaml:"url_tools"`
	// PatternTools are the tools whose Input "pattern" is a glob over paths.
	PatternTools []string `yaml:"pattern_tools"`
	// ExampleTools maps host tool names to what an inline example means for them.
	ExampleTools ExampleTools `yaml:"example_tools"`
	// PolicyKinds are the rule kinds a policy file may use.
	PolicyKinds []string   `yaml:"policy_kinds"`
	Limits      Limits     `yaml:"limits"`
	Taint       TaintCfg   `yaml:"taint"`
	Messages    Messages   `yaml:"messages"`
	ExampleEnv  ExampleEnv `yaml:"example_env"`
	// QuickReject is the cheap scan that leaves the analysis out for lines no rule can match.
	QuickReject QuickReject `yaml:"quick_reject"`
	// Context holds the data behind the context facts of the rules.
	Context ctxfacts.Settings `yaml:"context"`
	// DirChange names what moves a command to another directory.
	DirChange DirChange `yaml:"dir_change"`
	// Content holds the data of the analysers that read what a call writes
	// into manifests and registry files.
	Content ContentCfg `yaml:"content"`
}

// DirChange lists the ways a command line changes the directory its commands
// work in. The engine follows them to find where a command runs, see dirFlow.
type DirChange struct {
	// Commands change the directory of every later command of the line (cd).
	Commands []string `yaml:"commands"`
	// Flags maps a command to the options whose value is the directory it works
	// in (git -C DIR, make -C DIR, npm --prefix DIR). The spellings
	// `--flag=DIR` and `-fDIR` count too.
	Flags map[string][]string `yaml:"flags"`
}

// Limits bound the work and the size of what the engine accepts.
type Limits struct {
	MaxCommandBytes     int `yaml:"max_command_bytes"`
	MaxUnits            int `yaml:"max_units"`
	MaxPaths            int `yaml:"max_paths"`
	MaxPathBytes        int `yaml:"max_path_bytes"`
	MaxCodeBytes        int `yaml:"max_code_bytes"`
	MaxPolicyBytes      int `yaml:"max_policy_bytes"`
	MaxPolicyFiles      int `yaml:"max_policy_files"`
	MaxRulesPerPolicy   int `yaml:"max_rules_per_policy"`
	MaxPlaceholderBytes int `yaml:"max_placeholder_bytes"`
	MaxTraceSteps       int `yaml:"max_trace_steps"`
	MaxListDepth        int `yaml:"max_list_depth"`
	MaxExamplesPerRule  int `yaml:"max_examples_per_rule"`
	// MaxRedirectOperands bounds the operands of a command a redirect rewrites.
	MaxRedirectOperands int `yaml:"max_redirect_operands"`
}

// TaintCfg is the escalation matrix for tainted sessions.
type TaintCfg struct {
	// EscalateFrom is the lowest tier name that escalates ("semi" or "untrusted").
	EscalateFrom string `yaml:"escalate_from"`
	// GatedCaps are the capabilities that escalate one level under taint.
	GatedCaps []string `yaml:"gated_caps"`
}

// Messages are the engine-level texts, with {name} placeholders.
type Messages struct {
	DefaultAllow       string `yaml:"default_allow"`
	TaintEscalated     string `yaml:"taint_escalated"`
	UserAllowApplied   string `yaml:"user_allow_applied"`
	ProjectUnpinned    string `yaml:"project_unpinned"`
	ProjectInvalid     string `yaml:"project_invalid"`
	ProjectAllowIgnore string `yaml:"project_allow_ignored"`
	OversizeUnit       string `yaml:"oversize_unit"`
	InternalError      string `yaml:"internal_error"`
	TraceTruncated     string `yaml:"trace_truncated"`
	UnknownHost        string `yaml:"unknown_host"`
}

// ExampleTools classifies tool names for "Tool:input" examples.
type ExampleTools struct {
	Write []string `yaml:"write"`
	Read  []string `yaml:"read"`
	URL   []string `yaml:"url"`
	// Search lists the search tools whose example is "Tool:path::pattern":
	// the part after "::" is the text searched for, the "pattern" input.
	Search []string `yaml:"search"`
}

// ExampleEnv is the call environment used to run inline examples.
type ExampleEnv struct {
	Cwd        string `yaml:"cwd"`
	ProjectDir string `yaml:"project_dir"`
	Home       string `yaml:"home"`
	// Session and Scratchpad are the session id and the scratchpad directory
	// of the example call, so that examples of a rule that uses
	// {session_scratchpad} or the session target classes can fire.
	Session    string `yaml:"session"`
	Scratchpad string `yaml:"scratchpad"`
	// CanaryPaths and CanaryMarkers are the decoys of the example registry.
	CanaryPaths   []string `yaml:"canary_paths"`
	CanaryMarkers []string `yaml:"canary_markers"`
	// CanaryUnreadableWord in an example command makes the example registry unreadable.
	CanaryUnreadableWord string `yaml:"canary_unreadable_word"`
	// ContextCount and ContextName are what the example context reports: every
	// bool fact holds, a count is ContextCount, a detail is ContextName.
	ContextCount int    `yaml:"context_count"`
	ContextName  string `yaml:"context_name"`
}

// decodeStrict decodes one YAML document and rejects unknown keys. An empty
// document leaves out untouched.
func decodeStrict(data []byte, out any) error {
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(out); err != nil && !errors.Is(err, io.EOF) {
		return fmt.Errorf("policy: decode yaml: %w", err)
	}
	return nil
}

// configFrom applies an optional overlay to the defaults. An overlay is user
// text, so it is the one part of the config that is still parsed at run time.
func configFrom(defaults Config, overlay []byte) (*Config, error) {
	cfg := defaults
	if len(overlay) > 0 {
		if err := decodeStrict(overlay, &cfg); err != nil {
			return nil, err
		}
	}
	if err := cfg.validate(); err != nil {
		return nil, err
	}
	return &cfg, nil
}
