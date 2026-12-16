package policy

// PackSummary describes one pack of the rules in effect.
type PackSummary struct {
	Name  string
	Rules int
	// FromBundle is true when the pack comes from the bundle, false when it is
	// the built-in one.
	FromBundle bool
}

// ListPacks returns the packs of the built-in rules with the bundle applied
// (nil means built-in only), in evaluation order.
func ListPacks(b *Bundle) ([]PackSummary, error) {
	tb, err := builtinTables()
	if err != nil {
		return nil, err
	}
	if b != nil {
		if tb, err = b.apply(tb); err != nil {
			return nil, err
		}
	}
	out := make([]PackSummary, 0, len(tb.Defaults.Packs))
	for _, n := range tb.Defaults.Packs {
		bundled := inBundle(b, n)
		out = append(out, PackSummary{Name: n, Rules: len(tb.Packs[n].Rules), FromBundle: bundled})
	}
	return out, nil
}

func inBundle(b *Bundle, name string) bool {
	if b == nil {
		return false
	}
	_, ok := b.packs[name]
	return ok
}

// RuleSummary describes one rule of the rules in effect, for listings.
type RuleSummary struct {
	ID     string
	Pack   string
	Kind   string
	Intent string
	// Verdict is allow, ask or deny, as the rule is written.
	Verdict string
	// FromBundle is true when the rule comes from a bundle pack.
	FromBundle bool
	// Locked is true for a rule that no policy can relax.
	Locked bool
}

// ListRules returns every rule of the packs in effect, in evaluation order
// (nil means built-in only).
func ListRules(b *Bundle) ([]RuleSummary, error) {
	tb, err := builtinTables()
	if err != nil {
		return nil, err
	}
	if b != nil {
		if tb, err = b.apply(tb); err != nil {
			return nil, err
		}
	}
	var out []RuleSummary
	for _, n := range tb.Defaults.Packs {
		bundled := inBundle(b, n)
		for _, r := range tb.Packs[n].Rules {
			out = append(out, RuleSummary{ID: r.ID, Pack: n, Kind: r.Kind, Intent: r.Intent, Verdict: string(r.Verdict), FromBundle: bundled, Locked: r.Locked})
		}
	}
	return out, nil
}
