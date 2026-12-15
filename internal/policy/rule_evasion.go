package policy

import (
	"fmt"
	"regexp"
	"strings"
)

// evasionRule finds the ways a command hides what it runs from a reader and
// from a pattern match: IFS as a word separator, a glob in the command word,
// hidden or direction-changing characters, a host name that mixes scripts, a
// fork bomb by shape, and a move followed by a delete of the moved path. The
// checks look at the shape of the input, so a benign command that merely
// shares a word with an attack is not touched. Words, patterns and command
// lists come from the rule data.
type evasionRule struct {
	ruleMeta
	check string
	words []string
	pats  []*regexp.Regexp
	// movers and removers are the commands of the relocate-then-delete check.
	movers, removers map[string]struct{}
	// singleDashLong reads "-OutFile" as one option, not as a cluster.
	singleDashLong bool
	deco           *lazyDecoder
	targets        *targetModel
}

func evasionPlaceholders() []string { return []string{"cmd", "host", "arg"} }

// evasionChecks maps a check name to the unit it judges and the function that does it.
func evasionChecks() map[string]struct {
	kind unitKind
	run  func(r *evasionRule, u *unit) (fact string, hit bool)
} {
	type entry = struct {
		kind unitKind
		run  func(r *evasionRule, u *unit) (string, bool)
	}
	return map[string]entry{
		"ifs_separator":     {unitShell, (*evasionRule).ifsSeparator},
		"glob_command":      {unitCommand, (*evasionRule).globCommand},
		"hidden_characters": {unitShell, (*evasionRule).hiddenCharacters},
		"mixed_script_host": {unitCommand, (*evasionRule).mixedScriptHost},
		"fork_bomb":         {unitShell, (*evasionRule).forkBomb},
		"relocate_delete":   {unitShell, (*evasionRule).relocateDelete},
		"fetch_run":         {unitShell, (*evasionRule).fetchRun},
		"tree_run":          {unitShell, (*evasionRule).treeRun},
	}
}

func buildEvasionRule(spec *RuleSpec, d *deps) (Rule, error) {
	meta, err := newMeta(spec, d, evasionPlaceholders())
	if err != nil {
		return nil, err
	}
	if _, ok := evasionChecks()[spec.Check]; !ok {
		return nil, fmt.Errorf("unknown evasion check %q", spec.Check)
	}
	r := &evasionRule{ruleMeta: meta, check: spec.Check, deco: d.decoder, targets: d.targets, singleDashLong: spec.SingleDashLong}
	if r.words, err = d.expand(spec.Words); err != nil {
		return nil, err
	}
	pats, err := d.expand(spec.Patterns)
	if err != nil {
		return nil, err
	}
	for _, p := range pats {
		re, err := regexp.Compile(p)
		if err != nil {
			return nil, fmt.Errorf("pattern %q: %w", p, err)
		}
		r.pats = append(r.pats, re)
	}
	if r.movers, err = d.expandSet(spec.Sources, true); err != nil {
		return nil, err
	}
	if r.removers, err = d.expandSet(spec.Sinks, true); err != nil {
		return nil, err
	}
	return r, nil
}

// Evaluate implements [Rule].
func (r *evasionRule) Evaluate(u *unit) Outcome {
	c := evasionChecks()[r.check]
	if u.kind != c.kind {
		return Outcome{}
	}
	fact, hit := c.run(r, u)
	if !hit {
		return Outcome{}
	}
	return r.outcome(func(name string) string {
		switch name {
		case "host", "arg":
			return fact
		default:
			return u.subject()
		}
	})
}

// matchesAny reports whether any pattern of the rule matches s.
func (r *evasionRule) matchesAny(s string) bool {
	for _, re := range r.pats {
		if re.MatchString(s) {
			return true
		}
	}
	return false
}

func containsAnyWord(s string, words []string) bool {
	for _, w := range words {
		if w != "" && strings.Contains(s, w) {
			return true
		}
	}
	return false
}
