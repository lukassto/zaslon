package policy

import (
	"fmt"
	"path"
	"strings"
)

// parse decodes the lists, the access data and the packs. Any key that the
// format does not know is an error, so a bundle cannot carry anything but data.
func (b *Bundle) parse(files map[string][]byte, set BundleSettings) error {
	for name, data := range files {
		var err error
		switch {
		case name == set.Manifest:
		case name == set.ListsFile:
			b.lists = &ListsFile{}
			err = decodeStrict(data, b.lists)
		case name == set.AccessFile:
			b.access = &AccessFile{}
			err = decodeStrict(data, b.access)
		case path.Dir(name) == set.PackDir && strings.HasSuffix(name, set.PackExt):
			err = b.parsePack(strings.TrimSuffix(path.Base(name), set.PackExt), data)
		default:
			err = fmt.Errorf("%s is not a file of a rules bundle", name)
		}
		if err != nil {
			return fmt.Errorf("%w: %s: %w", ErrBundleInvalid, name, err)
		}
	}
	return nil
}

func (b *Bundle) parsePack(name string, data []byte) error {
	var pf PackFile
	if err := decodeStrict(data, &pf); err != nil {
		return err
	}
	if pf.Pack != name || pf.Version != 1 {
		return fmt.Errorf("the file declares pack %q version %d", pf.Pack, pf.Version)
	}
	b.packs[name] = pf
	return nil
}

// apply layers the bundle over the built-in tables: a pack of the bundle
// replaces the pack of the same name, and the shared lists and access data
// are replaced when the bundle carries them. The built-in tables are not
// changed. A pack the binary does not know and a weaker guard pack are errors.
func (b *Bundle) apply(builtin *Tables) (*Tables, error) {
	out := *builtin
	out.Packs = make(map[string]PackFile, len(builtin.Packs))
	for n, p := range builtin.Packs {
		out.Packs[n] = p
	}
	for _, n := range b.PackNames() {
		old, known := builtin.Packs[n]
		if !known {
			return nil, fmt.Errorf("%w: pack %s is not a pack of this binary", ErrBundleBinary, n)
		}
		if containsString(b.guard, n) {
			if err := guardNotWeaker(old, b.packs[n]); err != nil {
				return nil, err
			}
		}
		out.Packs[n] = b.packs[n]
	}
	if b.lists != nil {
		out.Lists = *b.lists
	}
	if b.access != nil {
		out.Access = *b.access
	}
	return &out, nil
}

// ruleNotWeaker compares one rule of the bundle with its built-in version.
func ruleNotWeaker(o, n RuleSpec) error {
	switch {
	case rank(n.Verdict) < rank(o.Verdict):
		return fmt.Errorf("%w: rule %s goes from %s to %s", ErrBundleWeakensGuard, o.ID, o.Verdict, n.Verdict)
	case o.Locked && !n.Locked:
		return fmt.Errorf("%w: rule %s is no longer locked", ErrBundleWeakensGuard, o.ID)
	case n.RelaxTo != "" && n.RelaxTo != o.RelaxTo:
		return fmt.Errorf("%w: rule %s may relax its verdict", ErrBundleWeakensGuard, o.ID)
	}
	return nil
}

// guardNotWeaker compares a guard pack of the bundle with the built-in one,
// rule by rule. Every built-in rule must stay with the same or a stricter
// verdict, locked rules stay locked, no rule may relax its verdict, and a new
// rule may not allow. What a rule matches is checked by the probes of
// CompareBundles, which run at install time.
func guardNotWeaker(old, bundled PackFile) error {
	have := make(map[string]RuleSpec, len(bundled.Rules))
	for _, r := range bundled.Rules {
		have[r.ID] = r
	}
	for _, o := range old.Rules {
		n, ok := have[o.ID]
		if !ok {
			return fmt.Errorf("%w: rule %s is missing", ErrBundleWeakensGuard, o.ID)
		}
		if err := ruleNotWeaker(o, n); err != nil {
			return err
		}
		delete(have, o.ID)
	}
	for id, n := range have {
		if n.Verdict == Allow && n.EscalateTo == "" || n.RelaxTo != "" {
			return fmt.Errorf("%w: new rule %s allows or relaxes", ErrBundleWeakensGuard, id)
		}
	}
	return nil
}
