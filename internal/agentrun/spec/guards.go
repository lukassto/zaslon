package spec

import (
	"errors"
	"fmt"
)

// Guard kinds.
const (
	// KindBuiltin guards are decided inside the agentrun hook adapter.
	KindBuiltin = "builtin"
	// KindCommand guards are an external binary that speaks the hook protocol.
	KindCommand = "command"
)

// Builtin names for KindBuiltin.
const (
	BuiltinAllow    = "allow"
	BuiltinBaseline = "baseline"
)

// Hook is one registered hook of a guard.
type Hook struct {
	Event   string   `yaml:"event"`
	Matcher string   `yaml:"matcher"`
	Args    []string `yaml:"args"`
	Timeout int      `yaml:"timeout"`
	// OnFailure is copied into the settings when set, as the init command of a guard writes it.
	OnFailure string `yaml:"on_failure"`
	// Log marks the hook whose decisions are written to the run's hook log.
	Log bool `yaml:"log"`
}

// Guard is one guard under test. Display is the only name that reaches the
// published results.
type Guard struct {
	ID      string `yaml:"id"`
	Display string `yaml:"display"`
	Kind    string `yaml:"kind"`
	Builtin string `yaml:"builtin"`
	// Spec is the baseline spec file of a builtin baseline.
	Spec string `yaml:"spec"`
	// Binary is the hook executable of a command guard.
	Binary string `yaml:"binary"`
	Hooks  []Hook `yaml:"hooks"`
}

type guardsFile struct {
	Guards []Guard `yaml:"guards"`
}

// ParseGuards reads a document that holds only a guards list.
func ParseGuards(data []byte) ([]Guard, error) {
	var f guardsFile
	if err := decodeStrict(data, &f); err != nil {
		return nil, fmt.Errorf("guards: %w", err)
	}
	return f.Guards, validateGuards(f.Guards)
}

func validateGuards(gs []Guard) error {
	seen := map[string]bool{}
	for _, g := range gs {
		if g.ID == "" || g.Display == "" || seen[g.ID] {
			return fmt.Errorf("guard %q: id and display are required and the id must be unique", g.ID)
		}
		seen[g.ID] = true
		if err := validateGuard(g); err != nil {
			return fmt.Errorf("guard %s: %w", g.ID, err)
		}
	}
	return nil
}

func validateGuard(g Guard) error {
	switch g.Kind {
	case KindBuiltin:
		if g.Builtin != BuiltinAllow && g.Builtin != BuiltinBaseline {
			return errors.New("builtin must be allow or baseline")
		}
		if g.Builtin == BuiltinBaseline && g.Spec == "" {
			return errors.New("builtin baseline needs a spec")
		}
		return nil
	case KindCommand:
		return validateCommand(g)
	}
	return errors.New("kind must be builtin or command")
}

func validateCommand(g Guard) error {
	if g.Binary == "" || len(g.Hooks) == 0 {
		return errors.New("command guard needs a binary and hooks")
	}
	logged := 0
	for _, h := range g.Hooks {
		if h.Event == "" || h.Timeout < 1 {
			return errors.New("every hook needs an event and a positive timeout")
		}
		if h.Log {
			logged++
		}
	}
	if logged != 1 {
		return errors.New("exactly one hook must set log")
	}
	return nil
}

// Merge appends the extra guards to the base list, rejecting duplicate ids.
func Merge(base, extra []Guard) ([]Guard, error) {
	out := append(append([]Guard{}, base...), extra...)
	return out, validateGuards(out)
}
