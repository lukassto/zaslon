package anchor

import (
	"strconv"

	"github.com/lukassto/zaslon/internal/audit"
)

// Problem codes of a check. The CLI maps each to a message.
const (
	ProblemPrevLink    = "prev_link"    // an anchor does not follow the one before it
	ProblemCount       = "count_order"  // a later anchor claims fewer entries
	ProblemBadSig      = "bad_sig"      // the signature does not verify
	ProblemUnsigned    = "unsigned"     // a pinned key is set and the anchor has no signature
	ProblemWrongKey    = "wrong_key"    // signed by a key other than the pinned one
	ProblemShort       = "chain_short"  // the log has fewer entries than the anchor counted
	ProblemHeadChanged = "head_changed" // the entry at the anchored position has another hash
	ProblemHeadAbsent  = "head_absent"  // a bare head hash is not in the log
)

// Problem is one finding of a check. Count is the anchored entry count or 0.
type Problem struct {
	Code  string
	Count int
	// Index is the 1-based position of the anchor in its store, 0 when none.
	Index int
}

// Result is the outcome of [Check].
type Result struct {
	Problems []Problem
	// Anchors is how many anchors were checked, Signed how many carry a signature.
	Anchors, Signed int
	// Latest is the newest anchor, zero when there is none.
	Latest Anchor
}

// OK is true when nothing was found.
func (r Result) OK() bool { return len(r.Problems) == 0 }

// Collector remembers the hash of the log entries at the positions anchors
// refer to, so one pass over the log serves every anchor.
type Collector struct {
	want map[int]bool
	got  map[int]string
	// Total is the number of entries seen.
	Total int
}

// NewCollector prepares for the entry counts of the anchors.
func NewCollector(anchors []Anchor) *Collector {
	c := &Collector{want: map[int]bool{}, got: map[int]string{}}
	for _, a := range anchors {
		c.want[a.Count] = true
	}
	return c
}

// Visit is the callback for [audit.Scan].
func (c *Collector) Visit(e audit.Entry) {
	c.Total++
	if c.want[c.Total] {
		c.got[c.Total] = e.Hash
	}
}

// Check verifies the anchors among themselves and against the log seen by c.
// pub is the pinned public key in hex, empty when none is pinned: signatures
// are then checked against the key each anchor names, which proves less.
func Check(anchors []Anchor, c *Collector, pub string) Result {
	r := Result{Anchors: len(anchors)}
	prev := audit.Genesis
	last := 0
	for i, a := range anchors {
		n := i + 1
		r.add(a.Prev != prev, ProblemPrevLink, a.Count, n)
		r.add(a.Count < last, ProblemCount, a.Count, n)
		r.sig(a, pub, n)
		r.position(a, c, n)
		if a.Sig != "" {
			r.Signed++
		}
		prev, last, r.Latest = a.Hash, max(last, a.Count), a
	}
	return r
}

func (r *Result) add(cond bool, code string, count, index int) {
	if cond {
		r.Problems = append(r.Problems, Problem{Code: code, Count: count, Index: index})
	}
}

func (r *Result) sig(a Anchor, pub string, n int) {
	if code := a.CheckSig(pub); code != "" {
		r.add(true, code, a.Count, n)
	}
}

// CheckSig judges the signature of a alone: it returns the problem code, or ""
// when nothing is wrong. pub is the pinned key in hex, empty when none is
// pinned: the signature is then checked against the key the anchor names.
func (a Anchor) CheckSig(pub string) string {
	switch {
	case pub != "" && a.Sig == "":
		return ProblemUnsigned
	case pub != "" && a.Pub != pub:
		return ProblemWrongKey
	case a.Sig != "" && !a.VerifySig(a.Pub):
		return ProblemBadSig
	}
	return ""
}

func (r *Result) position(a Anchor, c *Collector, n int) {
	if c.Total < a.Count {
		r.add(true, ProblemShort, a.Count, n)
		return
	}
	r.add(c.got[a.Count] != a.Head, ProblemHeadChanged, a.Count, n)
}

// Locator finds a bare head hash in the log.
type Locator struct {
	Hash string
	// At is the 1-based position of the entry with Hash, 0 when not seen.
	At int
	n  int
}

// Visit is the callback for [audit.Scan].
func (l *Locator) Visit(e audit.Entry) {
	l.n++
	if e.Hash == l.Hash && l.At == 0 {
		l.At = l.n
	}
}

// Position formats At for messages.
func (l *Locator) Position() string { return strconv.Itoa(l.At) }
