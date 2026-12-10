package policy

import (
	"sort"

	"github.com/lukassto/zaslon/internal/taint"
)

// Diff is what changes when a bundle replaces another set of rules. It is
// measured on the examples of all rules, which every pack carries: the same
// inputs go through both rule sets and the verdicts are compared.
type Diff struct {
	// Probes is the number of distinct inputs that were judged.
	Probes int
	// Counts maps "from>to" to the number of inputs whose verdict changed.
	Counts map[string]int
	// Weakening counts inputs whose verdict became less strict, Tightening
	// those that became stricter.
	Weakening, Tightening int
	// Guard lists inputs of the built-in guard packs that the new rules judge
	// less strictly than the built-in rules do. Anything here refuses the bundle.
	Guard []string
}

// Count returns how many inputs changed from one verdict to another.
func (d Diff) Count(from, to Verdict) int { return d.Counts[string(from)+">"+string(to)] }

// Changed reports whether any verdict differs.
func (d Diff) Changed() bool { return d.Weakening+d.Tightening > 0 }

// CompareBundles judges the examples of both rule sets with the rules of old
// (nil means the built-in rules) and of next, and counts the changes. The
// examples of next run as a check too, so a bundle whose own examples fail is an
// error. opts must not name policy files.
func CompareBundles(opts Options, oldB, next *Bundle) (Diff, error) {
	opts.UserPolicy, opts.ProjectPolicy, opts.Lookup, opts.Bundle = "", "", Lookup{}, nil
	base, err := withDefaults(opts)
	if err != nil {
		return Diff{}, err
	}
	builtin := base.tables
	build := func(b *Bundle, check bool) (*Engine, *Tables, error) {
		tb := builtin
		if b != nil {
			if tb, err = b.apply(builtin); err != nil {
				return nil, nil, err
			}
		}
		o := base
		o.tables, o.bundleApplied, o.CheckBuiltinExamples = tb, true, check
		e, err := New(o)
		return e, tb, err
	}
	eOld, tOld, err := build(oldB, false)
	if err != nil {
		return Diff{}, err
	}
	eNew, tNew, err := build(next, true)
	if err != nil {
		return Diff{}, err
	}
	eBuilt, _, err := build(nil, false)
	if err != nil {
		return Diff{}, err
	}
	d := Diff{Counts: map[string]int{}}
	probes := exampleInputs(tOld, nil)
	probes = append(probes, exampleInputs(tNew, probes)...)
	d.Probes = len(probes)
	for _, in := range probes {
		d.add(verdictOf(eOld, in), verdictOf(eNew, in))
	}
	set, err := LoadBundleSettings()
	if err != nil {
		return Diff{}, err
	}
	d.Guard = guardWeakened(eBuilt, eNew, builtin, set.GuardPacks)
	return d, nil
}

func (d *Diff) add(from, to Verdict) {
	switch {
	case rank(to) < rank(from):
		d.Weakening++
	case rank(to) > rank(from):
		d.Tightening++
	default:
		return
	}
	d.Counts[string(from)+">"+string(to)]++
}

func verdictOf(e *Engine, input string) Verdict {
	return e.Evaluate(e.exampleCall(input), taint.State{}).Verdict
}

// guardWeakened returns the examples of the guard packs of the built-in tables
// that the new engine judges less strictly than the built-in engine.
func guardWeakened(built, next *Engine, builtin *Tables, guard []string) []string {
	var out []string
	for _, in := range exampleInputsOf(builtin, guard, nil) {
		if rank(verdictOf(next, in)) < rank(verdictOf(built, in)) {
			out = append(out, in)
		}
	}
	return out
}

// exampleInputs returns the sorted examples of every pack that are not in skip.
func exampleInputs(tb *Tables, skip []string) []string {
	return exampleInputsOf(tb, tb.Defaults.Packs, skip)
}

func exampleInputsOf(tb *Tables, packs, skip []string) []string {
	seen := map[string]struct{}{}
	for _, s := range skip {
		seen[s] = struct{}{}
	}
	var out []string
	for _, p := range packs {
		for _, r := range tb.Packs[p].Rules {
			for _, in := range append(append([]string(nil), r.Examples.Match...), r.Examples.NotMatch...) {
				if _, dup := seen[in]; !dup {
					seen[in] = struct{}{}
					out = append(out, in)
				}
			}
		}
	}
	sort.Strings(out)
	return out
}

// CheckBundle builds the engine with the bundle and runs the examples of every
// rule, the self test that follows an install. Unlike the hook, it never falls
// back to the built-in rules: a bundle that does not build is an error.
func CheckBundle(opts Options, b *Bundle) error {
	opts.UserPolicy, opts.ProjectPolicy, opts.Lookup, opts.Bundle, opts.CheckBuiltinExamples = "", "", Lookup{}, b, true
	_, err := New(opts)
	return err
}
