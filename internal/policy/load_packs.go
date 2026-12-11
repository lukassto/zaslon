package policy

import (
	"errors"
	"fmt"
	"strings"
)

// loadPacks builds the rules of every pack named in the config, in order.
func loadPacks(base *Engine, reg Registry, d *deps, tb *Tables, check bool) ([]Rule, error) {
	var rules []Rule
	var errs []error
	ld := &ruleLoader{base: base, reg: reg, seen: map[string]struct{}{}, check: check}
	for _, name := range base.cfg.Packs {
		pf, err := tb.pack(name)
		if err != nil {
			return nil, err
		}
		if pf.Pack != name || pf.Version != 1 {
			return nil, fmt.Errorf("policy: pack file %s declares pack %q version %d", name, pf.Pack, pf.Version)
		}
		sd := d.scoped(pf.Lists)
		for i := range pf.Rules {
			r, err := ld.build(sd, &pf.Rules[i], name+".")
			if err != nil {
				errs = append(errs, err)
				continue
			}
			rules = append(rules, r)
		}
	}
	if len(errs) > 0 {
		return nil, errors.Join(errs...)
	}
	return rules, nil
}

// ruleLoader builds rules and keeps the ids it has seen, so ids stay unique
// across packs and policy files.
type ruleLoader struct {
	base  *Engine
	reg   Registry
	seen  map[string]struct{}
	check bool
	// scoped says the rules come from a policy file, the only place a rule may
	// carry a scope. A built-in rule never has one, so no file can narrow it.
	scoped bool
}

// build validates the id, builds the rule and optionally runs its examples.
func (ld *ruleLoader) build(d *deps, spec *RuleSpec, prefix string) (Rule, error) {
	return ld.buildIn(d, spec, prefix, nil)
}

// buildIn is build for a rule of a policy file whose file has the scope file,
// nil for none. The rule exists only where the scope of the file and its own
// scope apply.
func (ld *ruleLoader) buildIn(d *deps, spec *RuleSpec, prefix string, file *scope) (Rule, error) {
	if !strings.HasPrefix(spec.ID, prefix) || len(spec.ID) == len(prefix) {
		return nil, fmt.Errorf("policy: rule id %q must start with %q", spec.ID, prefix)
	}
	if _, dup := ld.seen[spec.ID]; dup {
		return nil, fmt.Errorf("policy: duplicate rule id %q", spec.ID)
	}
	ld.seen[spec.ID] = struct{}{}
	r, err := ld.reg.build(spec, d)
	if err != nil {
		return nil, err
	}
	if r, err = ld.withScope(r, spec, file, d); err != nil {
		return nil, err
	}
	if err := ld.base.registerRedirect(spec); err != nil {
		return nil, err
	}
	ld.base.quick.addRule(spec, d)
	if ld.check {
		if err := ld.base.checkExamples(r, spec); err != nil {
			return nil, err
		}
	}
	return r, nil
}

// withScope wraps the rule in its scopes and its agent gate. Both are refused
// outside a policy file.
func (ld *ruleLoader) withScope(r Rule, spec *RuleSpec, file *scope, d *deps) (Rule, error) {
	own, err := scopeOf(spec.AppliesIn, spec.NotAppliesIn)
	if err != nil {
		return nil, fmt.Errorf("policy: rule %s: %w", spec.ID, err)
	}
	agent, err := agentGateOf(spec, d)
	if err != nil {
		return nil, fmt.Errorf("policy: rule %s: %w", spec.ID, err)
	}
	var scopes []*scope
	for _, s := range []*scope{file, own} {
		if s != nil {
			scopes = append(scopes, s)
		}
	}
	if len(scopes) == 0 && agent == nil {
		return r, nil
	}
	if !ld.scoped {
		return nil, fmt.Errorf("policy: rule %s: applies_in, not_applies_in, agent and agent_types_any are for policy files only", spec.ID)
	}
	return &scopedRule{Rule: r, scopes: scopes, agent: agent}, nil
}
