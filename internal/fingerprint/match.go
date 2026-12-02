package fingerprint

import (
	"crypto/hmac"
	"slices"

	"github.com/lukassto/zaslon/internal/decode"
)

// probe is the key of a candidate window: its length and rolling hash.
type probe struct {
	n int
	h uint64
}

// Matcher searches texts for the values a [Set] has fingerprinted.
type Matcher struct {
	set     *Set
	cfg     Config
	dec     *decode.Decoder
	base    uint64
	lengths []int
	index   map[probe][]int
}

// NewMatcher prepares a set for searching. dec may be nil, then only the text
// itself is searched.
func NewMatcher(set *Set, cfg Config, dec *decode.Decoder) *Matcher {
	m := &Matcher{set: set, cfg: cfg, dec: dec, base: set.base(), lengths: set.lengths(), index: map[probe][]int{}}
	for i, e := range set.Entries {
		p := probe{e.Len, e.Roll}
		m.index[p] = append(m.index[p], i)
	}
	return m
}

// Empty reports whether there is nothing to search for.
func (m *Matcher) Empty() bool { return len(m.set.Entries) == 0 }

// Check returns the ids of the fingerprinted values found in the texts or in
// their decoded forms, sorted and without repeats. The work is bounded by the
// limits of the configuration and does not depend on time.
func (m *Matcher) Check(texts ...string) []string {
	if m.Empty() {
		return nil
	}
	found := map[string]bool{}
	budget := m.cfg.Limits.MaxTotal
	for _, text := range texts {
		m.scanText(text, found, &budget)
		if m.dec == nil {
			continue
		}
		m.dec.Walk(text, func(v decode.Variant) bool {
			m.scanText(v.Text, found, &budget)
			return false
		})
	}
	ids := make([]string, 0, len(found))
	for id := range found {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	return ids
}

// scanText searches one text. A text beyond max_text is searched at its head
// and its tail, so padding in front of a value does not hide it.
func (m *Matcher) scanText(text string, found map[string]bool, budget *int) {
	limit := m.cfg.Limits.MaxText
	if len(text) > limit {
		half := limit / 2
		m.scanText(text[:half], found, budget)
		m.scanText(text[len(text)-half:], found, budget)
		return
	}
	if *budget < len(text) {
		return
	}
	*budget -= len(text)
	for _, n := range m.lengths {
		m.scanLength(text, n, found)
	}
}

// scanLength slides a window of n bytes over text and confirms every window
// whose rolling hash is known.
func (m *Matcher) scanLength(text string, n int, found map[string]bool) {
	if len(text) < n {
		return
	}
	lead := power(m.base, n)
	h := rollHash(text[:n], m.base)
	for i := 0; ; i++ {
		if idx, ok := m.index[probe{n, h}]; ok {
			m.confirm(text[i:i+n], idx, found)
		}
		if i+n >= len(text) {
			return
		}
		h = slide(h, text[i], text[i+n], m.base, lead)
	}
}

func (m *Matcher) confirm(window string, candidates []int, found map[string]bool) {
	mac := m.set.mac(window)
	for _, i := range candidates {
		if hmac.Equal(m.set.Entries[i].MAC, mac) {
			found[m.set.Entries[i].ID] = true
		}
	}
}
