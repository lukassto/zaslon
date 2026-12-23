package policy

import (
	"fmt"
	"time"

	"github.com/lukassto/zaslon/internal/longopts"
)

// newDeps loads the shared lists and the access data and builds the models
// every rule factory shares.
func newDeps(cfg *Config, tb *Tables, fs FileSystem, now func() time.Time) (*deps, error) {
	lf := tb.Lists
	ad, err := newAccessData(tb.Access)
	if err != nil {
		return nil, err
	}
	d := &deps{cfg: cfg, lists: lf.Lists, access: ad, fold: fs.CaseInsensitive(), now: now, decoder: &lazyDecoder{}, abbrev: longopts.NewDefault()}
	sys, err := d.expand([]string{"@system_dirs"})
	if err != nil {
		return nil, err
	}
	tmp, err := d.expand([]string{"@temp_dirs"})
	if err != nil {
		return nil, err
	}
	tv, err := d.expand([]string{"@temp_vars"})
	if err != nil {
		return nil, err
	}
	d.targets = &targetModel{system: sys, temps: tmp, tempVars: tv}
	return d, nil
}

func loadEmbedded(name string, out any) error {
	raw, err := dataFiles.ReadFile(name)
	if err != nil {
		return fmt.Errorf("policy: read %s: %w", name, err)
	}
	if err := decodeStrict(raw, out); err != nil {
		return fmt.Errorf("policy: %s: %w", name, err)
	}
	return nil
}
