package policy

import (
	"errors"
	"fmt"
	"io/fs"
	"strings"

	"go.yaml.in/yaml/v3"
)

// RuleDoc is a rule as it is written in its policy file, for a person who
// wants to read it.
type RuleDoc struct {
	// YAML is the rule as written in the file, comments included.
	YAML string
	// Reason and Blast are the fields of the rule that tell why it exists.
	Reason string
	Blast  string
	// Examples are the golden examples of the rule.
	Examples RuleExamples
}

// RuleExamples are the inline examples of a rule: commands it must match and
// commands it must leave alone.
type RuleExamples struct {
	Match    []string `yaml:"match"`
	NotMatch []string `yaml:"not_match"`
}

// ruleFields is the part of a rule that [RuleDoc] reads.
type ruleFields struct {
	ID       string       `yaml:"id"`
	Reason   string       `yaml:"reason"`
	Blast    string       `yaml:"blast"`
	Examples RuleExamples `yaml:"examples"`
}

// ErrNoSuchRule is returned when no file holds a rule with the id.
var ErrNoSuchRule = errors.New("policy: no such rule")

// RuleDocFrom finds the rule with the id in the text of a policy file.
func RuleDocFrom(raw []byte, id string) (RuleDoc, error) {
	var root yaml.Node
	if err := yaml.Unmarshal(raw, &root); err != nil {
		return RuleDoc{}, fmt.Errorf("policy: read rule file: %w", err)
	}
	node, f := findRule(&root, id)
	if node == nil {
		return RuleDoc{}, ErrNoSuchRule
	}
	text, err := yaml.Marshal(node)
	if err != nil {
		return RuleDoc{}, fmt.Errorf("policy: write rule: %w", err)
	}
	return RuleDoc{YAML: strings.TrimRight(string(text), "\n"), Reason: f.Reason, Blast: f.Blast, Examples: f.Examples}, nil
}

// findRule returns the node of the rule with the id and its fields, nil when
// the document has no such rule.
func findRule(root *yaml.Node, id string) (*yaml.Node, ruleFields) {
	if len(root.Content) == 0 || root.Content[0].Kind != yaml.MappingNode {
		return nil, ruleFields{}
	}
	top := root.Content[0].Content
	for i := 0; i+1 < len(top); i += 2 {
		if top[i].Value != "rules" || top[i+1].Kind != yaml.SequenceNode {
			continue
		}
		for _, n := range top[i+1].Content {
			var f ruleFields
			if n.Decode(&f) == nil && f.ID == id {
				return n, f
			}
		}
	}
	return nil, ruleFields{}
}

// BuiltinRuleDoc finds a built-in rule in the pack files that ship with the
// binary.
func BuiltinRuleDoc(id string) (RuleDoc, error) {
	files, err := fs.Glob(dataFiles, "packs/*.yaml")
	if err != nil {
		return RuleDoc{}, fmt.Errorf("policy: list packs: %w", err)
	}
	for _, name := range files {
		raw, err := dataFiles.ReadFile(name)
		if err != nil {
			return RuleDoc{}, fmt.Errorf("policy: read pack: %w", err)
		}
		if !strings.Contains(string(raw), id) {
			continue
		}
		doc, err := RuleDocFrom(raw, id)
		if errors.Is(err, ErrNoSuchRule) {
			continue
		}
		return doc, err
	}
	return RuleDoc{}, ErrNoSuchRule
}
