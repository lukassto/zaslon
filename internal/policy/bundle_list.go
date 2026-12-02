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
		_, bundled := packOf(b, n)
		out = append(out, PackSummary{Name: n, Rules: len(tb.Packs[n].Rules), FromBundle: bundled})
	}
	return out, nil
}

func packOf(b *Bundle, name string) (PackFile, bool) {
	if b == nil {
		return PackFile{}, false
	}
	pf, ok := b.packs[name]
	return pf, ok
}
