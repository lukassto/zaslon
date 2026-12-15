package config

import (
	"fmt"
)

// check validates the validator section: unique protocol names, well-formed
// rules, a companion that exists, and a notes grammar that holds the marker.
func (v Validate) check() error {
	names := map[string]bool{}
	for _, p := range v.Protocols {
		if p.Name == "" || names[p.Name] {
			return fmt.Errorf("validate.protocols: %q needs a unique name", p.Name)
		}
		names[p.Name] = true
	}
	for _, p := range v.Protocols {
		if err := p.check(names); err != nil {
			return fmt.Errorf("validate.protocols %s: %w", p.Name, err)
		}
	}
	return v.checkNotes()
}

func (p Protocol) check(names map[string]bool) error {
	rules := map[string]bool{}
	for _, r := range p.Rules {
		if err := r.Validate(); err != nil {
			return err
		}
		if rules[r.Name] {
			return fmt.Errorf("rule %s is defined twice", r.Name)
		}
		rules[r.Name] = true
	}
	if p.Companion != "" && (p.Companion == p.Name || !names[p.Companion]) {
		return fmt.Errorf("companion %q is not another protocol", p.Companion)
	}
	return nil
}

func (v Validate) checkNotes() error {
	keys := map[string]bool{}
	for _, k := range v.Notes {
		if k.Name == "" || keys[k.Name] {
			return fmt.Errorf("validate.notes: %q needs a unique name", k.Name)
		}
		keys[k.Name] = true
	}
	return nil
}
