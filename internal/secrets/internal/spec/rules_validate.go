package spec

import (
	"encoding/hex"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// ValidateRules checks both rule files, and that ids are unique across them.
func ValidateRules(gen *GenRules, extra *ExtraRules) error {
	ids := newIDSet("rule")
	var p []error
	if gen.Source == "" {
		p = append(p, errors.New("generated rules name no source"))
	}
	for _, e := range gen.Excluded {
		if e.ID == "" || e.Reason == "" {
			p = append(p, fmt.Errorf("exclusion %+v needs an id and a reason", e))
		}
	}
	p = append(p, gen.GlobalAllow.validate("global allowlist")...)
	for i := range gen.Rules {
		p = append(p, validateRule(&gen.Rules[i], ids)...)
	}
	for i := range extra.Rules {
		p = append(p, validateRule(&extra.Rules[i], ids)...)
	}
	return joinProblems(p)
}

func validateRule(r *Rule, ids *idSet) []error {
	var p []error
	if err := ids.add(r.ID); err != nil {
		p = append(p, err)
	}
	if r.Desc == "" || r.Pattern == "" {
		p = append(p, fmt.Errorf("rule %q needs a description and a pattern", r.ID))
	}
	p = append(p, validateRuleTuning(r)...)
	for i := range r.Allow {
		p = append(p, r.Allow[i].validate(fmt.Sprintf("rule %q allow[%d]", r.ID, i))...)
	}
	return p
}

func validateRuleTuning(r *Rule) []error {
	var p []error
	if r.Entropy < 0 || r.Group < 0 {
		p = append(p, fmt.Errorf("rule %q has a negative entropy or group", r.ID))
	}
	for _, k := range r.Keywords {
		if k == "" || k != strings.ToLower(k) {
			p = append(p, fmt.Errorf("rule %q keyword %q must be non-empty and lower case", r.ID, k))
		}
	}
	if r.Seeded && (!strings.HasPrefix(r.Pattern, "^") || len(r.Keywords) == 0) {
		p = append(p, fmt.Errorf("seeded rule %q must start with ^ and have keywords", r.ID))
	}
	return append(p, validateRuleNames(r)...)
}

func validateRuleNames(r *Rule) []error {
	var p []error
	if !slices.Contains([]string{"", PrioGeneric, PrioContext, PrioSpecific}, r.Prio) {
		p = append(p, fmt.Errorf("rule %q has unknown priority %q", r.ID, r.Prio))
	}
	if r.Post != "" && !slices.Contains(PostNames(), r.Post) {
		p = append(p, fmt.Errorf("rule %q names unknown post check %q", r.ID, r.Post))
	}
	return p
}

func (a *Allow) validate(where string) []error {
	var p []error
	if !slices.Contains([]string{"", TargetSecret, TargetMatch, TargetLine}, a.Target) {
		p = append(p, fmt.Errorf("%s has unknown target %q", where, a.Target))
	}
	for _, w := range a.Stopwords {
		if w == "" || w != strings.ToLower(w) {
			p = append(p, fmt.Errorf("%s stopword %q must be non-empty and lower case", where, w))
		}
	}
	for _, d := range a.SecretSHA256 {
		if b, err := hex.DecodeString(d); err != nil || len(b) != 32 {
			p = append(p, fmt.Errorf("%s digest %q is not a SHA-256 hex digest", where, d))
		}
	}
	return p
}

// CheckPatterns compiles every regular expression of the rules, the allowlist
// ones included. The runtime compiles lazily, so this full check runs in the
// generator and in tests, where its cost does not matter.
func CheckPatterns(rules []Rule, global *Allow) error {
	var p []error
	for i := range rules {
		r := &rules[i]
		if _, err := regexp.Compile(r.Pattern); err != nil {
			p = append(p, fmt.Errorf("rule %q pattern: %w", r.ID, err))
		}
		for _, a := range r.Allow {
			p = append(p, compileAll(fmt.Sprintf("rule %q allow", r.ID), a.Regexes)...)
		}
	}
	if global != nil {
		p = append(p, compileAll("global allowlist", global.Regexes)...)
	}
	return joinProblems(p)
}

func compileAll(where string, patterns []string) []error {
	var p []error
	for _, re := range patterns {
		if _, err := regexp.Compile(re); err != nil {
			p = append(p, fmt.Errorf("%s regex: %w", where, err))
		}
	}
	return p
}
