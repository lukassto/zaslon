package policy

import (
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/lukassto/zaslon/internal/decode"
	"github.com/lukassto/zaslon/internal/longopts"
)

// deps is what rule factories need to build a rule: the config, the lists in
// scope and the shared models. It is built by [New] and never mutated after.
type deps struct {
	cfg     *Config
	lists   map[string][]string
	targets *targetModel
	access  *accessData
	fold    bool
	now     func() time.Time
	// decoder is built on first use: only a command with non-ASCII text needs it.
	decoder *lazyDecoder
	// abbrev expands abbreviated long options, shared by all rules.
	abbrev *longopts.Resolver
}

// scoped returns deps whose lists are the shared ones overlaid with local.
func (d *deps) scoped(local map[string][]string) *deps {
	merged := make(map[string][]string, len(d.lists)+len(local))
	for k, v := range d.lists {
		merged[k] = v
	}
	for k, v := range local {
		merged[k] = v
	}
	c := *d
	c.lists = merged
	return &c
}

// expand resolves "@name" items to the list they name, nested up to the
// configured depth. An unknown name is an error.
func (d *deps) expand(items []string) ([]string, error) {
	return d.expandDepth(items, d.cfg.Limits.MaxListDepth)
}

func (d *deps) expandDepth(items []string, depth int) ([]string, error) {
	out := make([]string, 0, len(items))
	for _, it := range items {
		if lit, ok := strings.CutPrefix(it, `\@`); ok {
			out = append(out, "@"+lit)
			continue
		}
		name, ok := strings.CutPrefix(it, "@")
		if !ok {
			out = append(out, it)
			continue
		}
		if depth <= 0 {
			return nil, fmt.Errorf("policy: list %q nests too deeply", name)
		}
		l, found := d.lists[name]
		if !found {
			return nil, fmt.Errorf("policy: unknown list @%s", name)
		}
		sub, err := d.expandDepth(l, depth-1)
		if err != nil {
			return nil, err
		}
		out = append(out, sub...)
	}
	return out, nil
}

// expandSet expands items into a lower-case set, for command names and flags
// that compare case-insensitively.
func (d *deps) expandSet(items []string, lower bool) (map[string]struct{}, error) {
	l, err := d.expand(items)
	if err != nil {
		return nil, err
	}
	set := make(map[string]struct{}, len(l))
	for _, s := range l {
		if lower {
			s = strings.ToLower(s)
		}
		set[s] = struct{}{}
	}
	return set, nil
}

// lazyDecoder builds the decoder of internal/decode on first use and shares it
// between all rules, so a hook call that never meets non-ASCII text never
// reads its data.
type lazyDecoder struct {
	once sync.Once
	dec  *decode.Decoder
	err  error
}

func (l *lazyDecoder) get() (*decode.Decoder, error) {
	l.once.Do(func() { l.dec, l.err = decode.Default() })
	return l.dec, l.err
}
