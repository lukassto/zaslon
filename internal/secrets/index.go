package secrets

import (
	"fmt"
	"sort"
	"sync"

	"github.com/lukassto/zaslon/internal/secrets/internal/spec"
)

// ruleIndex holds every rule and the keyword prefilter that decides which of
// them run on a chunk.
type ruleIndex struct {
	generated int
	extra     int
	always    []*rule
	keywords  []keywordRules

	globalOnce  sync.Once
	globalDef   spec.Allow
	globalAllow []compiledAllow
	globalErr   error
}

// keywordRules is the set of rules a lower case keyword enables.
type keywordRules struct {
	keyword string
	rules   []*rule
}

// buildIndex indexes the rules without compiling any regex.
func buildIndex(gen *spec.GenRules, extra *spec.ExtraRules, prios spec.Priorities, p *posts) (*ruleIndex, error) {
	idx := &ruleIndex{generated: len(gen.Rules), extra: len(extra.Rules), globalDef: gen.GlobalAllow}
	byKeyword := make(map[string][]*rule)
	for _, defs := range [][]spec.Rule{gen.Rules, extra.Rules} {
		for i := range defs {
			r, err := newRule(&defs[i], prios, p)
			if err != nil {
				return nil, err
			}
			if len(r.def.Keywords) == 0 {
				idx.always = append(idx.always, r)
			}
			for _, k := range r.def.Keywords {
				byKeyword[k] = append(byKeyword[k], r)
			}
		}
	}
	for k, rs := range byKeyword {
		idx.keywords = append(idx.keywords, keywordRules{keyword: k, rules: rs})
	}
	sort.Slice(idx.keywords, func(i, j int) bool { return idx.keywords[i].keyword < idx.keywords[j].keyword })
	return idx, nil
}

func newRule(def *spec.Rule, prios spec.Priorities, p *posts) (*rule, error) {
	post, err := p.lookup(def.Post)
	if err != nil {
		return nil, fmt.Errorf("rule %q: %w", def.ID, err)
	}
	return &rule{def: def, prio: priorityOf(def.Prio, prios), post: post}, nil
}

func priorityOf(name string, p spec.Priorities) int {
	switch name {
	case spec.PrioGeneric:
		return p.Generic
	case spec.PrioContext:
		return p.Context
	}
	return p.Specific
}

// global returns the compiled global allowlist, compiling it on first use.
func (idx *ruleIndex) global() ([]compiledAllow, error) {
	idx.globalOnce.Do(func() {
		idx.globalAllow, idx.globalErr = compileAllows([]spec.Allow{idx.globalDef})
	})
	return idx.globalAllow, idx.globalErr
}

// compileAll compiles every regex now. It is for tests and strict start-up.
func (idx *ruleIndex) compileAll() error {
	if _, err := idx.global(); err != nil {
		return err
	}
	check := func(rs []*rule) error {
		for _, r := range rs {
			if _, err := r.compile(); err != nil {
				return err
			}
		}
		return nil
	}
	if err := check(idx.always); err != nil {
		return err
	}
	for _, k := range idx.keywords {
		if err := check(k.rules); err != nil {
			return err
		}
	}
	return nil
}

// literalSet returns the rules with the given ids. An id that names no rule is
// skipped here and caught by the data test.
func (idx *ruleIndex) literalSet(ids []string) map[*rule]struct{} {
	want := make(map[string]struct{}, len(ids))
	for _, id := range ids {
		want[id] = struct{}{}
	}
	out := make(map[*rule]struct{}, len(ids))
	add := func(r *rule) {
		if _, ok := want[r.def.ID]; ok {
			out[r] = struct{}{}
		}
	}
	for _, r := range idx.always {
		add(r)
	}
	for _, k := range idx.keywords {
		for _, r := range k.rules {
			add(r)
		}
	}
	return out
}
