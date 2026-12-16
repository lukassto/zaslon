package bundle

import (
	"encoding/json"
	"errors"
	"slices"
	"time"

	"github.com/lukassto/zaslon/internal/audit"
	"github.com/lukassto/zaslon/internal/audit/anchor"
)

// Errors of building a bundle. The caller words them for the person.
var (
	// ErrNoEntries means that nothing in the log was selected.
	ErrNoEntries = errors.New("bundle: no entry was selected")
	// ErrNoAnchor means that no anchor counts the newest selected entry, so
	// nothing could vouch for it.
	ErrNoAnchor = errors.New("bundle: no anchor covers the newest selected entry")
	// ErrMismatch means that the log and the covering anchor disagree: the
	// log is shorter than the anchor says, or has another hash at its position.
	ErrMismatch = errors.New("bundle: the log does not match the covering anchor")
	// ErrTooLarge means that the excerpt needs more records than the limit allows.
	ErrTooLarge = errors.New("bundle: too many records")
	// ErrEntry means that an entry could not be written down again, which a
	// verified log never causes.
	ErrEntry = errors.New("bundle: an entry cannot be committed")
)

// Selector picks the entries to show.
type Selector func(audit.Entry) bool

// Meta is what the exporter says about the export.
type Meta struct {
	Now           time.Time
	TimeLayout    string
	ZaslonVersion string
	Filter        map[string]string
}

// Builder collects a bundle while the chain is walked once, see [audit.Scan].
// It keeps one record for every entry from the first selected one to the
// newest anchor, and nothing before it.
type Builder struct {
	cfg     Config
	anchors []anchor.Anchor
	sel     Selector
	last    int // the highest anchored count: the walk past it is not needed

	total    int
	first    int // chain position of the first selected entry, 0 before one
	lastSel  int
	records  []Record
	hashes   []string
	times    []string // the time of every selected entry, in order
	firstPrv string
	beyond   bool // a selected entry lies past the newest anchor
	err      error
}

// NewBuilder prepares a bundle from anchors. Only anchors that follow each
// other are expected: the caller loads them from one store.
func NewBuilder(cfg Config, anchors []anchor.Anchor, sel Selector) *Builder {
	b := &Builder{cfg: cfg, anchors: anchors, sel: sel}
	for _, a := range anchors {
		b.last = max(b.last, a.Count)
	}
	return b
}

// Visit is the callback for [audit.Scan].
func (b *Builder) Visit(e audit.Entry) {
	b.total++
	if b.err != nil {
		return
	}
	chosen := b.sel(e)
	if b.total > b.last {
		// Past the newest anchor nothing is kept, but a selected entry here has no anchor to vouch for it.
		b.beyond = b.beyond || chosen
		return
	}
	if b.first == 0 && !chosen {
		return
	}
	b.keep(e, chosen)
}

// keep appends the record of e: its stored line when it is shown, else its commitment.
func (b *Builder) keep(e audit.Entry, chosen bool) {
	line, err := audit.Line(e)
	switch {
	case err != nil:
		b.err = ErrEntry
		return
	case len(b.records) >= b.cfg.Limits.MaxRecords:
		b.err = ErrTooLarge
		return
	}
	if b.first == 0 {
		b.first, b.firstPrv = b.total, e.Prev
	}
	b.hashes = append(b.hashes, e.Hash)
	if chosen {
		b.lastSel = b.total
		b.times = append(b.times, e.Time)
		b.records = append(b.records, Record{Entry: line})
		return
	}
	c, _, err := audit.Commit(line)
	if err != nil {
		b.err = ErrEntry
		return
	}
	b.records = append(b.records, Record{Link: &Link{State: c.State, Tail: c.Tail}})
}

// covering returns the anchor with the smallest count that is not below n.
func (b *Builder) covering(n int) (anchor.Anchor, bool) {
	var best anchor.Anchor
	found := false
	for _, a := range b.anchors {
		if a.Count >= n && (!found || a.Count < best.Count) {
			best, found = a, true
		}
	}
	return best, found
}

// Finish ends the walk and returns the bundle, sealed with its digest.
func (b *Builder) Finish(m Meta) (Document, error) {
	switch {
	case b.err != nil:
		return Document{}, b.err
	case b.beyond:
		return Document{}, ErrNoAnchor
	case b.first == 0:
		return Document{}, ErrNoEntries
	}
	a, ok := b.covering(b.lastSel)
	if !ok {
		return Document{}, ErrNoAnchor
	}
	n := a.Count - b.first + 1
	if n < 1 || n > len(b.records) || b.hashes[n-1] != a.Head {
		return Document{}, ErrMismatch
	}
	recs := slices.Clone(b.records[:n])
	times := b.shownTimes(n)
	d := Document{
		Format: b.cfg.Format, Version: FormatVersion,
		Anchors: []json.RawMessage{a.Line()},
		Records: recs,
		Manifest: Manifest{
			Created: m.Now.UTC().Format(m.TimeLayout), ZaslonVersion: m.ZaslonVersion, Filter: b.clip(m.Filter),
			FirstIndex: b.first, LastIndex: a.Count, Entries: len(times), Omitted: n - len(times),
			FirstTime: times[0], LastTime: times[len(times)-1], FirstPrev: b.firstPrv, Head: a.Head,
		},
	}
	var err error
	if d.Digest, err = digest(d); err != nil {
		return Document{}, err
	}
	return d, nil
}

// shownTimes returns the times of the shown entries among the first n records.
func (b *Builder) shownTimes(n int) []string {
	shown := 0
	for _, r := range b.records[:n] {
		if r.Link == nil {
			shown++
		}
	}
	return b.times[:shown]
}

// clip shortens the filter values of the manifest to the configured length.
// An empty filter is nil, so the field is left out of the file.
func (b *Builder) clip(filter map[string]string) map[string]string {
	if len(filter) == 0 {
		return nil
	}
	out := make(map[string]string, len(filter))
	for k, v := range filter {
		if r := []rune(v); len(r) > b.cfg.FilterValueMax {
			v = string(r[:b.cfg.FilterValueMax])
		}
		out[k] = v
	}
	return out
}
