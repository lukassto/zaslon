package canary

import "slices"

// Hit says that a decoy value appeared in a text. It names the canary by id and
// short hash reference and never carries the value or the surrounding text.
type Hit struct {
	CanaryID string `json:"canary_id"`
	Ref      string `json:"ref"`
	Kind     string `json:"kind"`
	// Form is the encoding the value was found in: plain, base64, base64url or hex.
	Form string `json:"form"`
	// View is the copy of the text it was found in: text, split, percent or
	// percent-split. Anything but text means the value was cut up or escaped.
	View string `json:"view"`
}

// tag links a needle to the canary and the encoding it came from.
type tag struct {
	canary int
	form   int
}

// Matcher finds decoy values in text. It is immutable and safe for concurrent use.
type Matcher struct {
	ac        *automaton
	tags      [][]tag
	canaries  []Canary
	forms     []string
	refs      []string
	strip     *stripper
	viewNames []string
	maxScan   int
	maxHits   int
}

// entry is a canary together with its anchors, the input of a Matcher.
type entry struct {
	canary  Canary
	anchors []string
}

// newMatcher indexes every anchor of every entry in every configured encoding.
func newMatcher(entries []entry, cfg Config) *Matcher {
	m := &Matcher{
		forms:     cfg.Match.Forms,
		strip:     newStripper(cfg.Match.StripChars),
		viewNames: cfg.Match.Views,
		maxScan:   cfg.Limits.MaxScanBytes,
		maxHits:   cfg.Limits.MaxHits,
	}
	set := &needleSet{index: map[string]int{}}
	for ci, e := range entries {
		m.canaries = append(m.canaries, e.canary)
		m.refs = append(m.refs, e.canary.Ref(cfg.Hash))
		for fi, name := range cfg.Match.Forms {
			build, _ := formFor(name)
			for _, anchor := range e.anchors {
				for _, n := range usable(build(anchor), cfg.Match.MinNeedleLength) {
					set.add(n, tag{canary: ci, form: fi})
				}
			}
		}
	}
	m.tags = set.tags
	if len(set.needles) > 0 {
		m.ac = buildAutomaton(set.needles)
	}
	return m
}

// Match returns the decoys whose values appear in text, in plain form or in
// one of the configured encodings, also when whitespace or quotes were put
// inside the value. Results are ordered by canary age, then encoding, and
// capped at the configured maximum. Text beyond the scan limit is searched at
// its start and end only.
func (m *Matcher) Match(text string) []Hit {
	if m == nil || m.ac == nil || text == "" {
		return nil
	}
	text = window(text, m.maxScan)
	found := map[tag]string{}
	for _, v := range m.views(text) {
		m.scan(v, found)
	}
	return m.hits(found)
}

// scan marks every tag that occurs in the view. The first view that finds a
// tag names it, and the text itself always runs first.
func (m *Matcher) scan(v view, found map[tag]string) {
	m.ac.scan(v.text, func(id int32) bool {
		for _, t := range m.tags[id] {
			if _, seen := found[t]; !seen {
				found[t] = v.name
			}
		}
		return true
	})
}

func (m *Matcher) hits(found map[tag]string) []Hit {
	if len(found) == 0 {
		return nil
	}
	tags := make([]tag, 0, len(found))
	for t := range found {
		tags = append(tags, t)
	}
	slices.SortFunc(tags, func(a, b tag) int {
		if a.canary != b.canary {
			return a.canary - b.canary
		}
		return a.form - b.form
	})
	tags = tags[:min(len(tags), m.maxHits)]
	out := make([]Hit, len(tags))
	for i, t := range tags {
		c := m.canaries[t.canary]
		out[i] = Hit{CanaryID: c.ID, Ref: m.refs[t.canary], Kind: c.Kind, Form: m.forms[t.form], View: found[t]}
	}
	return out
}

// window keeps the first and last half of the limit when text is longer, so
// the cost of a scan has a ceiling.
func window(text string, limit int) string {
	if len(text) <= limit {
		return text
	}
	half := limit / 2
	return text[:half] + "\n" + text[len(text)-half:]
}
