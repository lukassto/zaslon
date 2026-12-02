package spec

import (
	"errors"
	"fmt"
	"strings"
)

// Validate checks the table and reports all problems at once.
func (c *Commands) Validate() error {
	names := newIDSet("command name")
	var p []error
	for i := range c.Commands {
		cmd := &c.Commands[i]
		for _, n := range cmd.Names {
			if err := names.add(n); err != nil {
				p = append(p, err)
			}
		}
		p = append(p, cmd.validate()...)
	}
	return joinProblems(p)
}

func (c *Command) validate() []error {
	var p []error
	label := strings.Join(c.Names, ",")
	if len(c.Names) == 0 || len(c.Rules) == 0 {
		p = append(p, fmt.Errorf("command %q needs names and rules", label))
	}
	for i := range c.Rules {
		p = append(p, c.Rules[i].validate(c, fmt.Sprintf("command %q rule %d", label, i))...)
	}
	return p
}

func (r *CommandRule) validate(c *Command, where string) []error {
	p := r.validateVerdict(c, where)
	if r.When != nil {
		p = append(p, r.When.validate(where)...)
	}
	return p
}

func (r *CommandRule) validateVerdict(c *Command, where string) []error {
	switch r.Verdict {
	case "", VerdictMatch:
		rule, cat := firstNonEmpty(r.Rule, c.Rule), firstNonEmpty(r.Category, c.Category)
		if !ValidID(rule) || cat == "" || r.Why == "" {
			return []error{fmt.Errorf("%s needs a well formed rule id, a category and a reason", where)}
		}
	case VerdictAllow:
		if r.When == nil || r.Rule != "" || r.Why != "" {
			return []error{fmt.Errorf("%s: an allow verdict needs a condition and reports nothing", where)}
		}
	default:
		return []error{fmt.Errorf("%s has unknown verdict %q", where, r.Verdict)}
	}
	return nil
}

func firstNonEmpty(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

// leaves counts how many operators of the condition are set.
func (c *Cond) leaves() int {
	n := 0
	for _, set := range []bool{
		len(c.All) > 0, len(c.Any) > 0, c.Not != nil, len(c.Seq) > 0, len(c.Words) > 0,
		len(c.Flags) > 0, len(c.Contains) > 0, len(c.Format) > 0, c.WordCount != nil,
		c.WordsOver != nil, c.ArgCount != nil, c.WordContains != "", c.WordLacks != "",
		c.WordLettersWith != "", c.WordCredentialName, len(c.FirstWord) > 0,
	} {
		if set {
			n++
		}
	}
	return n
}

func (c *Cond) validate(where string) []error {
	if c.leaves() != 1 {
		return []error{fmt.Errorf("%s: a condition needs exactly one operator, has %d", where, c.leaves())}
	}
	p := c.validateChildren(where)
	return append(p, c.validateOperands(where)...)
}

func (c *Cond) validateChildren(where string) []error {
	var p []error
	for i := range c.All {
		p = append(p, c.All[i].validate(where)...)
	}
	for i := range c.Any {
		p = append(p, c.Any[i].validate(where)...)
	}
	if c.Not != nil {
		p = append(p, c.Not.validate(where)...)
	}
	return p
}

func (c *Cond) validateOperands(where string) []error {
	var p []error
	for _, list := range [][]string{c.Seq, c.Words, c.Contains, c.Format, c.FirstWord} {
		for _, w := range list {
			if w != strings.ToLower(w) {
				p = append(p, fmt.Errorf("%s: operand %q must be lower case", where, w))
			}
		}
	}
	for _, n := range []*int{c.WordCount, c.WordsOver, c.ArgCount} {
		if n != nil && *n < 0 {
			p = append(p, errors.New(where+": counts must not be negative"))
		}
	}
	if c.WordLettersWith != "" && len(c.WordLettersWith) != 1 {
		p = append(p, errors.New(where+": word_letters_with takes one letter"))
	}
	return p
}
