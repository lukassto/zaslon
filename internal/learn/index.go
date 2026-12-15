package learn

import (
	"encoding/json"
	"io/fs"
	"time"

	"github.com/lukassto/zaslon/internal/approval"
	"github.com/lukassto/zaslon/internal/audit"
)

// IndexVersion is the on-disk version of the index file ("v"). The file is a
// cache: any other version is dropped and rebuilt from the audit log.
const IndexVersion = 1

const indexMode = 0o600

// Ask is one ask of the log that can become evidence, kept in the index.
type Ask struct {
	Time    string `json:"t"`
	Rule    string `json:"r"`
	Shape   string `json:"s"`
	Project string `json:"p"`
	Session string `json:"x,omitempty"`
	ToolUse string `json:"u,omitempty"`
	Tainted bool   `json:"k,omitempty"`
	// Ran says a post entry of the same tool use followed.
	Ran bool `json:"n,omitempty"`
}

// Index is a cache of the asks of the audit log, so that `learn --match` does
// not read the whole log for every call. It holds nothing the log does not
// hold. It is never trusted for a decision to create an approval: that
// decision re-reads the log. A damaged or planted index can therefore remove
// or invent a suggestion on a screen, but it can never create an approval.
type Index struct {
	Version int `json:"v"`
	// Binary is the zaslon version that filtered the asks. Another version
	// filters differently, so the index is rebuilt.
	Binary string `json:"binary"`
	// Rotated names the rotated log files the index covers. A rotation changes it.
	Rotated []string `json:"rotated"`
	// Pos is the position in the live log file up to which asks were read.
	Pos  audit.Resume `json:"pos"`
	Asks []Ask        `json:"asks"`
}

// StateFS is the file access of the index and the state file. A write has to
// be atomic, like the one of the osfs package.
type StateFS interface {
	ReadFile(name string) ([]byte, error)
	WriteFile(name string, data []byte, perm fs.FileMode) error
}

// Indexer keeps the index of one log up to date.
type Indexer struct {
	FS StateFS
	// File is the index file, Log the live audit log.
	File, Log string
	// Binary is the zaslon version, see [Index.Binary].
	Binary string
	AC     approval.Config
	Cfg    Config
}

// Refresh returns the index with every entry of the log up to now. It reads
// only what was appended since the last call when the saved index still fits
// the log, and the whole chain otherwise. An error means no answer: a caller
// treats it as "no suggestion".
func (x Indexer) Refresh(now time.Time) (*Index, error) {
	idx := x.load()
	rotated, err := rotatedNames(x.Log)
	if err != nil {
		return nil, err
	}
	if idx != nil && sameNames(idx.Rotated, rotated) {
		// Any failure to continue from the saved position, a position inside a
		// line included, means the saved index does not belong to this log. The
		// rebuild below then fails too when the log itself is the problem.
		if next, err := x.advance(idx); err == nil {
			x.save(next, now)
			return next, nil
		}
	}
	idx, err = x.rebuild(rotated)
	if err != nil {
		return nil, err
	}
	x.save(idx, now)
	return idx, nil
}

// load reads the saved index. Anything wrong with it means there is none.
func (x Indexer) load() *Index {
	data, err := x.FS.ReadFile(x.File)
	if err != nil {
		return nil
	}
	var idx Index
	if json.Unmarshal(data, &idx) != nil || idx.Version != IndexVersion || idx.Binary != x.Binary {
		return nil
	}
	return &idx
}

func (x Indexer) newIndex(rotated []string) *Index {
	return &Index{Version: IndexVersion, Binary: x.Binary, Rotated: rotated, Asks: []Ask{}}
}

// advance reads the entries after the saved position into a copy of idx.
func (x Indexer) advance(idx *Index) (*Index, error) {
	next := x.newIndex(idx.Rotated)
	next.Asks = append(next.Asks, idx.Asks...)
	g := newIngest(next, x.AC)
	pos, err := audit.ScanFrom(x.Log, idx.Pos, g.entry)
	if err != nil {
		return nil, err
	}
	next.Pos = pos
	return next, nil
}

// rebuild reads the rotated files and the live log from the start.
func (x Indexer) rebuild(rotated []string) (*Index, error) {
	idx := x.newIndex(rotated)
	g := newIngest(idx, x.AC)
	pos, err := audit.ScanChainFrom(x.Log, g.entry)
	if err != nil {
		return nil, err
	}
	idx.Pos = pos
	return idx, nil
}

// save writes the index without the asks older than the window. A failure is
// ignored: the index is a cache, and the next call rebuilds it.
func (x Indexer) save(idx *Index, now time.Time) {
	cutoff := now.AddDate(0, 0, -x.Cfg.WindowDays)
	kept := idx.Asks[:0:0]
	for _, a := range idx.Asks {
		if t, err := time.Parse(time.RFC3339Nano, a.Time); err == nil && !t.Before(cutoff) {
			kept = append(kept, a)
		}
	}
	idx.Asks = kept
	if data, err := json.Marshal(idx); err == nil {
		_ = x.FS.WriteFile(x.File, data, indexMode)
	}
}

// ingest adds the entries of a log to an index.
type ingest struct {
	idx     *Index
	ac      approval.Config
	pending map[runKey][]int
}

func newIngest(idx *Index, ac approval.Config) *ingest {
	g := &ingest{idx: idx, ac: ac, pending: map[runKey][]int{}}
	for i, a := range idx.Asks {
		if !a.Ran && a.ToolUse != "" {
			k := runKey{a.Session, a.ToolUse}
			g.pending[k] = append(g.pending[k], i)
		}
	}
	return g
}

func (g *ingest) entry(e audit.Entry) {
	switch {
	case e.Event == "pre" && countsAsAsk(e, g.ac):
		g.idx.Asks = append(g.idx.Asks, Ask{Time: e.Time, Rule: e.Rule, Shape: e.Shape, Project: e.Project, Session: e.Session, ToolUse: e.ToolUse, Tainted: e.Tainted})
		if e.ToolUse != "" {
			k := runKey{e.Session, e.ToolUse}
			g.pending[k] = append(g.pending[k], len(g.idx.Asks)-1)
		}
	case e.Event == "post" && e.ToolUse != "":
		k := runKey{e.Session, e.ToolUse}
		for _, i := range g.pending[k] {
			g.idx.Asks[i].Ran = true
		}
		delete(g.pending, k)
	}
}

// Entries returns the index as the audit entries that [Tally] reads, so the
// evidence rules exist in one place only.
func (i *Index) Entries() []audit.Entry {
	out := make([]audit.Entry, 0, 2*len(i.Asks))
	for _, a := range i.Asks {
		out = append(out, audit.Entry{
			Event: "pre", Verdict: "ask", Time: a.Time, Session: a.Session, ToolUse: a.ToolUse,
			Rule: a.Rule, Shape: a.Shape, Project: a.Project, Tainted: a.Tainted,
		})
		if a.Ran {
			out = append(out, audit.Entry{Event: "post", Time: a.Time, Session: a.Session, ToolUse: a.ToolUse})
		}
	}
	return out
}

func rotatedNames(log string) ([]string, error) {
	names, err := audit.RotatedNames(log)
	if names == nil {
		names = []string{}
	}
	return names, err
}

func sameNames(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
