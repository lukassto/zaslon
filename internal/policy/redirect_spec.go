package policy

import (
	"errors"
	"fmt"
	"strings"
)

// Redirect operand modes.
const (
	// RedirectOperandsValues allows only the listed operand values, and none at all.
	RedirectOperandsValues = "values"
	// RedirectOperandsAny allows any literal operands up to the limit.
	RedirectOperandsAny = "any"
	// RedirectOperandsPaths allows existing paths below the project root, each with its own base name.
	RedirectOperandsPaths = "paths"
)

// Placeholders of a redirect step word. A word is either a literal or exactly
// one of these, so no text of the original command is ever spliced into a word.
const (
	redirectArgs     = "{args}"
	redirectOperands = "{operands}"
	redirectTrash    = "{trash}"
)

// RedirectSpec describes the reversible form of one command. The rewrite is
// built from the parsed argument vector and refused when the original has any
// shape the spec does not list, so a spec is an allow list, not a pattern.
type RedirectSpec struct {
	// Words are the leading words after the command name, exactly as given.
	Words []string `yaml:"words"`
	// Flags are the only flags the original may carry.
	Flags []string `yaml:"flags"`
	// Operands is the operand mode, one of values, any or paths.
	Operands string `yaml:"operands"`
	// OperandValues are the allowed operands of mode values.
	OperandValues []string `yaml:"operand_values"`
	// ReplaceFlags maps a flag of the original to the flag that takes its place.
	ReplaceFlags map[string]string `yaml:"replace_flags"`
	// ReplaceFirstOperand maps the first operand to its replacement, for a mode
	// argument such as the 777 of chmod.
	ReplaceFirstOperand map[string]string `yaml:"replace_first_operand"`
	// Steps are the commands that run in order, each a list of words. A word is a
	// literal or one of {args}, {operands} and {trash}. Empty steps mean the
	// original command with the replacements applied.
	Steps [][]string `yaml:"steps"`
	// Note names what the rewrite does, for the notice and for explain.
	Note string `yaml:"note"`

	// commands are the command names of the rule that owns the spec, set when
	// the rule is registered. A rewrite is built only for one of them, so a spec
	// never rewrites a command the rule does not describe.
	commands []string
}

// IsSet reports whether the rule has a redirect.
func (s RedirectSpec) IsSet() bool { return s.Operands != "" }

// validate checks a spec of a built-in rule.
func (s RedirectSpec) validate() error {
	switch s.Operands {
	case RedirectOperandsValues, RedirectOperandsAny, RedirectOperandsPaths:
	default:
		return fmt.Errorf("redirect operands must be values, any or paths, got %q", s.Operands)
	}
	if s.Operands == RedirectOperandsValues && len(s.OperandValues) == 0 {
		return errors.New("redirect operands mode values needs operand_values")
	}
	if s.Note == "" {
		return errors.New("redirect needs a note")
	}
	for _, st := range s.Steps {
		if err := validateStep(st, s.Operands); err != nil {
			return err
		}
	}
	return nil
}

func validateStep(step []string, mode string) error {
	if len(step) == 0 || strings.HasPrefix(step[0], "{") {
		return errors.New("redirect step must start with a literal command name")
	}
	for _, w := range step {
		if strings.HasPrefix(w, "{") || strings.HasSuffix(w, "}") {
			switch w {
			case redirectArgs, redirectOperands, redirectTrash:
			default:
				return fmt.Errorf("redirect step: unknown placeholder %q", w)
			}
		}
		if w == redirectTrash && mode != RedirectOperandsPaths {
			return errors.New("redirect step: {trash} needs operands mode paths")
		}
	}
	return nil
}

// registerRedirect validates the redirect of a built-in rule and keeps it by rule id.
func (e *Engine) registerRedirect(spec *RuleSpec) error {
	if !spec.Redirect.IsSet() {
		return nil
	}
	if err := spec.Redirect.validate(); err != nil {
		return fmt.Errorf("policy: rule %s: %w", spec.ID, err)
	}
	if spec.Verdict == Deny || spec.Locked {
		return fmt.Errorf("policy: rule %s: a deny or locked rule cannot have a redirect", spec.ID)
	}
	r := spec.Redirect
	r.commands = spec.Commands
	e.redirects[spec.ID] = r
	return nil
}
