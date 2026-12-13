package shell

import "fmt"

// fileLimits is the data file with the default limits.
const fileLimits = "limits.yml"

// Defaults of the three limits that are part of the public API. They mirror
// data/limits.yml, a test keeps both in step. Code should read the effective
// values from [Analyzer.Limits], because callers may override them.
const (
	// MaxInput is the largest command string, in bytes, that Analyze parses.
	MaxInput = 1 << 20
	// MaxCommands is the most simple commands one Analysis can hold.
	MaxCommands = 2000
	// MaxReason is the longest Reason, in bytes.
	MaxReason = 500
)

// Limits are the resource caps of an analysis. They exist so that a hostile
// or accidental input cannot make the guard slow or large. Hitting a cap is
// never silent: the result is marked Unparseable (nothing else can be trusted)
// or Dynamic, and a note says which cap it was.
//
// The defaults come from data/limits.yml. In [Options], a zero field keeps the
// default and a positive one replaces it. A negative value is an error.
type Limits struct {
	// MaxInput is the largest command string, in bytes, that is parsed.
	MaxInput int `yaml:"max_input"`
	// MaxCommands is the most simple commands one Analysis can hold.
	MaxCommands int `yaml:"max_commands"`
	// MaxTreeDepth bounds the recursion over the syntax tree.
	MaxTreeDepth int `yaml:"max_tree_depth"`
	// MaxStringDepth is how many levels of "bash -c", eval and friends are
	// parsed recursively before the result turns Dynamic.
	MaxStringDepth int `yaml:"max_string_depth"`
	// MaxBraceWords is how many words one brace expression may expand to.
	MaxBraceWords int `yaml:"max_brace_words"`
	// MaxFields is how many fields one word may split into.
	MaxFields int `yaml:"max_fields"`
	// MaxWordFields is how many fields the brace variants of one word may
	// produce together.
	MaxWordFields int `yaml:"max_word_fields"`
	// MaxWordParts is how many parts one resolved word may consist of.
	MaxWordParts int `yaml:"max_word_parts"`
	// MaxValueLen is the longest variable value or resolved word kept.
	MaxValueLen int `yaml:"max_value_len"`
	// MaxParseBytes bounds the total size of nested strings that are parsed
	// again (bash -c, eval, remote commands, heredoc scripts).
	MaxParseBytes int `yaml:"max_parse_bytes"`
	// MaxWork bounds the bytes of resolved words over the whole analysis.
	MaxWork int `yaml:"max_work"`
	// MaxRaw is the longest Raw text kept per command.
	MaxRaw int `yaml:"max_raw"`
	// MaxNotes is how many distinct notes one Analysis keeps.
	MaxNotes int `yaml:"max_notes"`
	// MaxReason is the longest Reason, in bytes.
	MaxReason int `yaml:"max_reason"`
	// MaxWrapperChain bounds how many wrappers are peeled off one command.
	MaxWrapperChain int `yaml:"max_wrapper_chain"`
	// MaxLoopWords is the longest word list of a for loop whose body is
	// analysed once per word.
	MaxLoopWords int `yaml:"max_loop_words"`
	// MaxLoopIterations is how many loop iterations one analysis unrolls in
	// total. A loop over either limit keeps its variable unknown.
	MaxLoopIterations int `yaml:"max_loop_iterations"`
}

// limitField names one Limits field for validation and for the placeholders
// of the notes catalogue.
type limitField struct {
	key   string
	value *int
	bytes bool
}

// fields lists every limit with its data key.
func (l *Limits) fields() []limitField {
	return []limitField{
		{"max_input", &l.MaxInput, true},
		{"max_commands", &l.MaxCommands, false},
		{"max_tree_depth", &l.MaxTreeDepth, false},
		{"max_string_depth", &l.MaxStringDepth, false},
		{"max_brace_words", &l.MaxBraceWords, false},
		{"max_fields", &l.MaxFields, false},
		{"max_word_fields", &l.MaxWordFields, false},
		{"max_word_parts", &l.MaxWordParts, false},
		{"max_value_len", &l.MaxValueLen, true},
		{"max_parse_bytes", &l.MaxParseBytes, true},
		{"max_work", &l.MaxWork, true},
		{"max_raw", &l.MaxRaw, true},
		{"max_notes", &l.MaxNotes, false},
		{"max_reason", &l.MaxReason, true},
		{"max_wrapper_chain", &l.MaxWrapperChain, false},
		{"max_loop_words", &l.MaxLoopWords, false},
		{"max_loop_iterations", &l.MaxLoopIterations, false},
	}
}

// resolveLimits merges the overrides into the defaults and validates the
// result. Every default must be positive, an override must not be negative.
func resolveLimits(defaults, over Limits) (Limits, error) {
	out := defaults
	of, df := over.fields(), out.fields()
	for i, d := range df {
		if *d.value <= 0 {
			return Limits{}, fmt.Errorf("limits: %s must be positive, the data has %d", d.key, *d.value)
		}
		switch ov := *of[i].value; {
		case ov < 0:
			return Limits{}, fmt.Errorf("limits: %s must not be negative, got %d", d.key, ov)
		case ov > 0:
			*d.value = ov
		}
	}
	return out, nil
}
