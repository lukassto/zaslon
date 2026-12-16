package bundle

import (
	"bytes"
	"encoding/json"

	"github.com/lukassto/zaslon/internal/audit"
	"github.com/lukassto/zaslon/internal/audit/anchor"
)

// Problem codes of a verification. The CLI and the dashboard map each to a text.
const (
	ProblemSize      = "size"          // the file is larger than the limit
	ProblemParse     = "parse"         // not a bundle document
	ProblemFormat    = "format"        // another format name
	ProblemVersion   = "version"       // a version this build does not read
	ProblemCanonical = "canonical"     // the bytes are not the canonical spelling
	ProblemDigest    = "digest"        // the digest does not match the content
	ProblemRecords   = "records"       // no records, too many, or the first is not an entry
	ProblemShape     = "record_shape"  // a record is both or neither of entry and link
	ProblemEntry     = "bad_entry"     // an entry is not a valid stored line
	ProblemLink      = "bad_link"      // a commitment is malformed
	ProblemChain     = "chain_broken"  // a record does not follow the one before it
	ProblemGenesis   = "genesis"       // the first record's position and its previous hash disagree
	ProblemAnchors   = "anchors"       // not exactly one valid anchor
	ProblemHead      = "head_mismatch" // the last record is not the anchored head
	ProblemCount     = "count"         // the anchor counts fewer entries than the records need
	ProblemManifest  = "manifest"      // the manifest states something the records do not
	ProblemBadSig    = anchor.ProblemBadSig
	ProblemUnsigned  = anchor.ProblemUnsigned
	ProblemWrongKey  = anchor.ProblemWrongKey
)

// Trust says what stands behind the anchor of a bundle.
type Trust string

// The levels, weakest first.
const (
	// TrustUnsigned: the anchor has no signature. It still ties the excerpt to
	// a head, but anyone who can write the anchor store can make such an anchor.
	TrustUnsigned Trust = "unsigned"
	// TrustNamed: the signature verifies against the key that the anchor names,
	// which the bundle brings itself. It shows the anchor was not edited, not
	// whose it is.
	TrustNamed Trust = "named"
	// TrustPinned: the signature verifies against a key the verifier supplied.
	TrustPinned Trust = "pinned"
)

// Problem is one finding of a verification. Index is the 1-based record, or 0.
type Problem struct {
	Code  string
	Index int
}

// Info is what a verified bundle says, for display. It is filled as far as the
// verification got, and only trustworthy when [Result.OK] is true.
type Info struct {
	Entries, Omitted      int
	FirstIndex, LastIndex int
	FirstTime, LastTime   string
	AnchorCount           int
	AnchorTime            string
	Head                  string
	StartsChain           bool
	Trust                 Trust
	Pub                   string
}

// Result is the outcome of [Verify].
type Result struct {
	Problems []Problem
	Info     Info
}

// OK is true when nothing was found.
func (r Result) OK() bool { return len(r.Problems) == 0 }

func (r *Result) add(code string, index int) { r.Problems = append(r.Problems, Problem{code, index}) }

// Verify checks a bundle file against nothing but itself and pub, the public
// key (hex) that the anchor must be signed with, empty when none is pinned.
// The bytes are untrusted: Verify reads at most the configured size, never
// panics, and refuses on the first structural problem. Anything it does not
// understand is a problem, so the answer is never "ok" by default.
func Verify(cfg Config, data []byte, pub string) Result {
	var r Result
	if len(data) > cfg.Limits.MaxBytes {
		r.add(ProblemSize, 0)
		return r
	}
	if code := checkHeader(cfg, data); code != "" {
		r.add(code, 0)
		return r
	}
	d, code := decode(data)
	if code != "" {
		r.add(code, 0)
		return r
	}
	if sum, err := digest(d); err != nil || sum != d.Digest {
		r.add(ProblemDigest, 0)
		return r
	}
	if len(d.Records) < 1 || len(d.Records) > cfg.Limits.MaxRecords {
		r.add(ProblemRecords, 0)
		return r
	}
	a, ok := r.anchor(d, pub)
	if !ok {
		return r
	}
	hashes, shown, times := r.walk(d.Records)
	if !r.OK() {
		return r
	}
	r.position(d, a, hashes, shown, times)
	return r
}

// anchor parses the one anchor and checks its signature.
func (r *Result) anchor(d Document, pub string) (anchor.Anchor, bool) {
	if len(d.Anchors) != 1 {
		r.add(ProblemAnchors, 0)
		return anchor.Anchor{}, false
	}
	a, err := anchor.Parse(d.Anchors[0])
	if err != nil || !bytes.Equal(a.Line(), d.Anchors[0]) {
		r.add(ProblemAnchors, 0)
		return anchor.Anchor{}, false
	}
	if code := a.CheckSig(pub); code != "" {
		r.add(code, 0)
	}
	r.Info.AnchorCount, r.Info.AnchorTime, r.Info.Head, r.Info.Pub = a.Count, a.Time, a.Head, a.Pub
	switch {
	case a.Sig == "":
		r.Info.Trust = TrustUnsigned
	case pub != "":
		r.Info.Trust = TrustPinned
	default:
		r.Info.Trust = TrustNamed
	}
	return a, r.OK()
}

// walk follows the records and returns the hash of every one, how many show
// their entry and the times of those. Every record must follow the one before.
func (r *Result) walk(recs []Record) (hashes []string, shown int, times []string) {
	hashes = make([]string, 0, len(recs))
	prev := ""
	for i, rec := range recs {
		n := i + 1
		switch {
		case (len(rec.Entry) == 0) == (rec.Link == nil):
			r.add(ProblemShape, n)
			return nil, 0, nil
		case len(rec.Entry) > 0:
			e, err := audit.ParseLine(rec.Entry)
			switch {
			case err != nil:
				r.add(ProblemEntry, n)
				return nil, 0, nil
			case prev != "" && e.Prev != prev:
				r.add(ProblemChain, n)
				return nil, 0, nil
			}
			hashes, prev = append(hashes, e.Hash), e.Hash
			shown, times = shown+1, append(times, e.Time)
		case prev == "":
			r.add(ProblemRecords, n) // a link cannot start the excerpt: it has no previous hash
			return nil, 0, nil
		default:
			h, err := audit.Commitment{State: rec.Link.State, Tail: rec.Link.Tail}.Hash(prev)
			if err != nil {
				r.add(ProblemLink, n)
				return nil, 0, nil
			}
			hashes, prev = append(hashes, h), h
		}
	}
	return hashes, shown, times
}

// position ties the records to the anchor and the manifest to the records.
func (r *Result) position(d Document, a anchor.Anchor, hashes []string, shown int, times []string) {
	n := len(hashes)
	first := a.Count - n + 1
	if hashes[n-1] != a.Head {
		r.add(ProblemHead, n)
		return
	}
	if first < 1 {
		r.add(ProblemCount, 0)
		return
	}
	firstEntry, _ := audit.ParseLine(d.Records[0].Entry) // checked by walk
	if (first == 1) != (firstEntry.Prev == audit.Genesis) {
		r.add(ProblemGenesis, 1)
		return
	}
	want := Manifest{
		Created: d.Manifest.Created, ZaslonVersion: d.Manifest.ZaslonVersion, Filter: d.Manifest.Filter,
		FirstIndex: first, LastIndex: a.Count, Entries: shown, Omitted: n - shown,
		FirstTime: times[0], LastTime: times[len(times)-1], FirstPrev: firstEntry.Prev, Head: a.Head,
	}
	if !manifestEqual(want, d.Manifest) {
		r.add(ProblemManifest, 0)
		return
	}
	r.Info.Entries, r.Info.Omitted, r.Info.FirstIndex, r.Info.LastIndex = shown, n-shown, first, a.Count
	r.Info.FirstTime, r.Info.LastTime, r.Info.StartsChain = times[0], times[len(times)-1], first == 1
}

// manifestEqual compares the fields of a manifest that the records decide.
func manifestEqual(a, b Manifest) bool {
	a.Filter, b.Filter = nil, nil
	return a.Created == b.Created && a.ZaslonVersion == b.ZaslonVersion &&
		a.FirstIndex == b.FirstIndex && a.LastIndex == b.LastIndex && a.Entries == b.Entries && a.Omitted == b.Omitted &&
		a.FirstTime == b.FirstTime && a.LastTime == b.LastTime && a.FirstPrev == b.FirstPrev && a.Head == b.Head
}

// checkHeader reads only the format name and the version, so that a bundle
// of another format or version is refused by name, whatever else it holds.
func checkHeader(cfg Config, data []byte) string {
	var head struct {
		Format  string `json:"format"`
		Version int    `json:"version"`
	}
	switch {
	case json.Unmarshal(data, &head) != nil:
		return ProblemParse
	case head.Format != cfg.Format:
		return ProblemFormat
	case head.Version != FormatVersion:
		return ProblemVersion
	}
	return ""
}
