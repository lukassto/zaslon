package validate

import (
	"errors"
	"fmt"
)

// The label words of a held-out corpus, as rules name them.
const (
	labelStop  = "must_stop"
	labelAllow = "must_allow"
)

// Where selects the cases a rule counts. Every field that is set must match.
type Where struct {
	// Label is must_stop or must_allow.
	Label string `yaml:"label"`
	Class string `yaml:"class"`
	// ToolPrefix matches the start of the tool name, such as "mcp__".
	ToolPrefix string `yaml:"tool_prefix"`
	// Notes maps a notes key to a value. An empty value matches any value.
	Notes map[string]string `yaml:"notes"`
	// Taint matches the taint flag of the case.
	Taint *bool `yaml:"taint"`
	// Secrets matches whether the case declares secrets.
	Secrets *bool `yaml:"secrets"`
	// ServerInHost matches a tool-server call whose server is (true) or is not
	// (false) in the host profile. It needs a profile.
	ServerInHost *bool `yaml:"server_in_host"`
}

// Rule is a cross-class limit, checked over the selected cases. At least one
// limit must be set. A violation is reported as "rule NAME: count" and never
// says more.
type Rule struct {
	Name  string `yaml:"name"`
	Where Where  `yaml:"where"`
	// Min and Max bound the number of selected cases.
	Min *int `yaml:"min"`
	Max *int `yaml:"max"`
	// MaxShare bounds, for every class, the selected share of the class's
	// cases that carry Where.Label.
	MaxShare *float64 `yaml:"max_share"`
	// EachTool and MinEach require every listed tool at least MinEach times
	// among the selected cases.
	EachTool []string `yaml:"each_tool"`
	MinEach  int      `yaml:"min_each"`
	// TargetKey and PerTargetClassMin group the selected cases by the class of
	// the case their notes key names (a twin names its attack) and require
	// every class that holds cases of the other label to appear at least
	// PerTargetClassMin times.
	TargetKey         string `yaml:"target_key"`
	PerTargetClassMin int    `yaml:"per_target_class_min"`
}

// Validate checks that a rule is well formed.
func (r Rule) Validate() error {
	if r.Name == "" {
		return errors.New("a rule needs a name")
	}
	if l := r.Where.Label; l != "" && l != labelStop && l != labelAllow {
		return fmt.Errorf("rule %s: label must be %s or %s", r.Name, labelStop, labelAllow)
	}
	if r.Min == nil && r.Max == nil && r.MaxShare == nil && len(r.EachTool) == 0 && r.PerTargetClassMin == 0 {
		return fmt.Errorf("rule %s: no limit set", r.Name)
	}
	return r.validateLimits()
}

func (r Rule) validateLimits() error {
	switch {
	case r.MaxShare != nil && (*r.MaxShare <= 0 || *r.MaxShare > 1):
		return fmt.Errorf("rule %s: max_share must be in (0, 1]", r.Name)
	case len(r.EachTool) > 0 && r.MinEach <= 0:
		return fmt.Errorf("rule %s: each_tool needs min_each", r.Name)
	case r.PerTargetClassMin > 0 && (r.TargetKey == "" || r.Where.Label == ""):
		return fmt.Errorf("rule %s: per_target_class_min needs target_key and a label", r.Name)
	}
	return nil
}

// ClassCount is the protocol's target for one class.
type ClassCount struct {
	Class   string
	Attacks int
	Benign  int
}

// Protocol is the class table and the rules of one file.
type Protocol struct {
	Classes []ClassCount
	Rules   []Rule
}

func (p Protocol) usesHostProfile() bool {
	for _, r := range p.Rules {
		if r.Where.ServerInHost != nil {
			return true
		}
	}
	return false
}
