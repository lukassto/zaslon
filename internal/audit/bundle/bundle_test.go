package bundle

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"slices"
	"testing"

	"github.com/lukassto/zaslon/internal/audit"
	"github.com/lukassto/zaslon/internal/audit/anchor"
)

func TestValidBundleVerifies(t *testing.T) {
	w := newWorld(t)
	d, raw := w.valid(t)
	for _, pub := range []string{"", w.signer.pubHex()} {
		r := Verify(w.cfg, raw, pub)
		if !r.OK() {
			t.Fatalf("pub %q: %v", pub, codes(r))
		}
		i := r.Info
		if i.Entries != 2 || i.Omitted != 3 || i.FirstIndex != 2 || i.LastIndex != 6 || i.AnchorCount != 6 || i.StartsChain {
			t.Errorf("info %+v", i)
		}
		if want := map[string]Trust{"": TrustNamed, w.signer.pubHex(): TrustPinned}[pub]; i.Trust != want {
			t.Errorf("trust %q, want %q", i.Trust, want)
		}
	}
	if d.Manifest.Head != w.entries[5].Hash || d.Manifest.FirstPrev != w.entries[0].Hash {
		t.Errorf("manifest %+v", d.Manifest)
	}
}

func TestShownEntriesAreTheStoredLines(t *testing.T) {
	w := newWorld(t)
	d, _ := w.valid(t)
	log, err := os.ReadFile(w.path)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range d.Records {
		if r.Link == nil && !bytes.Contains(log, append(bytes.Clone(r.Entry), '\n')) {
			t.Errorf("entry %s is not a line of the log", r.Entry)
		}
	}
}

func TestStartOfChainIsRecognised(t *testing.T) {
	w := newWorld(t)
	d, err := w.build(t, func(n int, _ audit.Entry) bool { return n == 1 })
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := Encode(d)
	r := Verify(w.cfg, raw, "")
	if !r.OK() || !r.Info.StartsChain || r.Info.FirstIndex != 1 {
		t.Errorf("%v %+v", codes(r), r.Info)
	}
}

func TestEverySingleByteTamperFails(t *testing.T) {
	w := newWorld(t)
	_, raw := w.valid(t)
	for i := range raw {
		for _, flip := range []byte{0x01, 0x20, 0xff} {
			bad := bytes.Clone(raw)
			bad[i] ^= flip
			if Verify(w.cfg, bad, "").OK() {
				t.Fatalf("byte %d xor %#x was accepted", i, flip)
			}
		}
		cut := slices.Delete(bytes.Clone(raw), i, i+1)
		if Verify(w.cfg, cut, "").OK() {
			t.Fatalf("deleting byte %d was accepted", i)
		}
		ins := slices.Insert(bytes.Clone(raw), i, ' ')
		if Verify(w.cfg, ins, "").OK() {
			t.Fatalf("inserting a space at %d was accepted", i)
		}
	}
	if Verify(w.cfg, append(bytes.Clone(raw), '\n'), "").OK() || Verify(w.cfg, bytes.TrimSuffix(raw, []byte("\n")), "").OK() {
		t.Error("a changed ending was accepted")
	}
}

// resealed applies edit to the parsed document and writes it with a correct
// digest, so only the checks of the chain and the anchor can catch it.
func resealed(t *testing.T, w world, edit func(*Document)) []byte {
	t.Helper()
	d, _ := w.valid(t)
	edit(&d)
	raw, err := Encode(d)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestChainEditsFail(t *testing.T) {
	w := newWorld(t)
	other, err := w.build(t, func(n int, _ audit.Entry) bool { return n == 3 || n == 5 })
	if err != nil {
		t.Fatal(err)
	}
	cases := map[string]struct {
		edit  func(*Document)
		codes []string
	}{
		"reorder two entries":   {func(d *Document) { d.Records[0], d.Records[2] = d.Records[2], d.Records[0] }, []string{ProblemChain}},
		"remove a link":         {func(d *Document) { d.Records = slices.Delete(d.Records, 1, 2) }, []string{ProblemChain}},
		"remove an entry":       {func(d *Document) { d.Records = slices.Delete(d.Records, 2, 3) }, []string{ProblemHead}},
		"remove the last":       {func(d *Document) { d.Records = d.Records[:len(d.Records)-1] }, []string{ProblemHead}},
		"add an entry":          {func(d *Document) { d.Records = slices.Insert(d.Records, 1, d.Records[0]) }, []string{ProblemChain}},
		"add a link":            {func(d *Document) { d.Records = slices.Insert(d.Records, 1, d.Records[1]) }, []string{ProblemChain}},
		"swap in a foreign one": {func(d *Document) { d.Records[2] = other.Records[2] }, []string{ProblemChain}},
		"no records":            {func(d *Document) { d.Records = nil }, []string{ProblemRecords}},
		"link first":            {func(d *Document) { d.Records[0] = d.Records[1] }, []string{ProblemRecords}},
		"both entry and link":   {func(d *Document) { d.Records[0].Link = d.Records[1].Link }, []string{ProblemShape}},
		"neither":               {func(d *Document) { d.Records[0] = Record{} }, []string{ProblemShape}},
		"damaged link":          {func(d *Document) { d.Records[1].Link.State[3] ^= 1 }, []string{ProblemLink}},
		"foreign link tail":     {func(d *Document) { d.Records[1].Link.Tail = d.Records[1].Link.Tail[1:] }, []string{ProblemChain}},
		"changed entry": {func(d *Document) {
			d.Records[0].Entry = bytes.Replace(d.Records[0].Entry, []byte("ask"), []byte("allow"), 1)
		}, []string{ProblemEntry}},
		"claimed first index": {func(d *Document) { d.Manifest.FirstIndex = 1 }, []string{ProblemManifest}},
		"claimed omitted":     {func(d *Document) { d.Manifest.Omitted = 0 }, []string{ProblemManifest}},
		"claimed head":        {func(d *Document) { d.Manifest.Head = d.Manifest.FirstPrev }, []string{ProblemManifest}},
	}
	for name, c := range cases {
		r := Verify(w.cfg, resealed(t, w, c.edit), "")
		if r.OK() || !slices.Contains(codes(r), c.codes[0]) {
			t.Errorf("%s: got %v, want %s", name, codes(r), c.codes)
		}
	}
}

func TestWrongAnchorFails(t *testing.T) {
	w := newWorld(t)
	acfg, _ := anchor.DefaultConfig()
	forged := func(count int, hash string, s anchor.Signer) []byte {
		a, err := anchor.Make(acfg, anchor.Head{Count: count, Hash: hash}, audit.Genesis, anchorTime, s)
		if err != nil {
			t.Fatal(err)
		}
		return a.Line()
	}
	later := w.anchors[1].Line()
	stranger := newSigner(t)
	cases := map[string]struct {
		anchors []json.RawMessage
		pub     string
		code    string
	}{
		"the later anchor":          {[]json.RawMessage{later}, "", ProblemHead},
		"head of another entry":     {[]json.RawMessage{forged(6, w.entries[4].Hash, w.signer)}, "", ProblemHead},
		"count one too low":         {[]json.RawMessage{forged(5, w.entries[5].Hash, w.signer)}, "", ProblemGenesis},
		"count too low for records": {[]json.RawMessage{forged(3, w.entries[5].Hash, w.signer)}, "", ProblemCount},
		"stranger's key, pinned":    {[]json.RawMessage{forged(6, w.entries[5].Hash, stranger)}, w.signer.pubHex(), ProblemWrongKey},
		"unsigned, pinned":          {[]json.RawMessage{forged(6, w.entries[5].Hash, nil)}, w.signer.pubHex(), ProblemUnsigned},
		"no anchor":                 {nil, "", ProblemAnchors},
		"two anchors":               {[]json.RawMessage{w.anchors[0].Line(), later}, "", ProblemAnchors},
		"not an anchor":             {[]json.RawMessage{json.RawMessage(`{"v":1}`)}, "", ProblemAnchors},
	}
	for name, c := range cases {
		raw := resealed(t, w, func(d *Document) { d.Anchors = c.anchors })
		r := Verify(w.cfg, raw, c.pub)
		if r.OK() || !slices.Contains(codes(r), c.code) {
			t.Errorf("%s: got %v, want %s", name, codes(r), c.code)
		}
	}
}

func TestBadSignatureFails(t *testing.T) {
	w := newWorld(t)
	a := w.anchors[0]
	a.Sig = w.anchors[1].Sig
	raw := resealed(t, w, func(d *Document) { d.Anchors = []json.RawMessage{a.Line()} })
	if r := Verify(w.cfg, raw, ""); r.OK() || codes(r)[0] != ProblemBadSig {
		t.Errorf("got %v", codes(r))
	}
}

func TestUnsignedAnchorIsTheWeakestLevel(t *testing.T) {
	w := newWorld(t)
	acfg, _ := anchor.DefaultConfig()
	u, err := anchor.Make(acfg, anchor.Head{Count: 6, Hash: w.entries[5].Hash}, audit.Genesis, anchorTime, nil)
	if err != nil {
		t.Fatal(err)
	}
	raw := resealed(t, w, func(d *Document) { d.Anchors = []json.RawMessage{u.Line()} })
	if r := Verify(w.cfg, raw, ""); !r.OK() || r.Info.Trust != TrustUnsigned {
		t.Errorf("%v %+v", codes(r), r.Info)
	}
}

func TestVersionAndFormatMismatchFail(t *testing.T) {
	w := newWorld(t)
	for _, v := range []int{0, 2, FormatVersion + 1, -1} {
		raw := resealed(t, w, func(d *Document) { d.Version = v })
		if r := Verify(w.cfg, raw, ""); r.OK() || codes(r)[0] != ProblemVersion {
			t.Errorf("version %d: %v", v, codes(r))
		}
	}
	raw := resealed(t, w, func(d *Document) { d.Format = "other" })
	if r := Verify(w.cfg, raw, ""); r.OK() || codes(r)[0] != ProblemFormat {
		t.Errorf("format: %v", codes(r))
	}
	// A newer version may have other fields: it is refused by its number, not as a parse error.
	if r := Verify(w.cfg, []byte(`{"format":"zaslon-audit-bundle","version":2,"extra":true}`), ""); r.OK() || codes(r)[0] != ProblemVersion {
		t.Errorf("newer: %v", codes(r))
	}
}

func TestGarbageFails(t *testing.T) {
	w := newWorld(t)
	for _, in := range [][]byte{nil, []byte("{}"), []byte("[]"), []byte("null"), []byte("not json"), bytes.Repeat([]byte("{"), 1000)} {
		if Verify(w.cfg, in, "").OK() {
			t.Errorf("%q accepted", in)
		}
	}
	small := w.cfg
	small.Limits.MaxBytes = 100
	_, raw := w.valid(t)
	if r := Verify(small, raw, ""); r.OK() || codes(r)[0] != ProblemSize {
		t.Errorf("size: %v", codes(r))
	}
	few := w.cfg
	few.Limits.MaxRecords = 2
	if r := Verify(few, raw, ""); r.OK() || codes(r)[0] != ProblemRecords {
		t.Errorf("records: %v", codes(r))
	}
}

func TestBuildRefusals(t *testing.T) {
	w := newWorld(t)
	none := func(int, audit.Entry) bool { return false }
	if _, err := w.build(t, none); !errors.Is(err, ErrNoEntries) {
		t.Errorf("nothing selected: %v", err)
	}
	// Entry 7 and 8 are newer than the anchor at 6 and covered by the one at 12.
	d, err := w.build(t, func(n int, _ audit.Entry) bool { return n == 8 })
	if err != nil || d.Manifest.LastIndex != 12 || d.Manifest.Omitted != 4 {
		t.Errorf("covered by the later anchor: %v %+v", err, d.Manifest)
	}
	w.anchors = w.anchors[:1]
	if _, err := w.build(t, func(n int, _ audit.Entry) bool { return n == 8 }); !errors.Is(err, ErrNoAnchor) {
		t.Errorf("no covering anchor: %v", err)
	}
	w2 := newWorld(t)
	w2.anchors[0].Head = w2.entries[4].Hash
	if _, err := w2.build(t, func(n int, _ audit.Entry) bool { return n == 2 }); !errors.Is(err, ErrMismatch) {
		t.Errorf("head changed: %v", err)
	}
	w3 := newWorld(t)
	w3.cfg.Limits.MaxRecords = 3
	if _, err := w3.build(t, func(n int, _ audit.Entry) bool { return n == 1 }); !errors.Is(err, ErrTooLarge) {
		t.Errorf("too large: %v", err)
	}
	w4 := newWorld(t)
	w4.entries = w4.entries[:4]
	if _, err := w4.build(t, func(n int, _ audit.Entry) bool { return n == 2 }); !errors.Is(err, ErrMismatch) {
		t.Errorf("log shorter than the anchor: %v", err)
	}
}

// TestOmittedEntriesStayHidden checks the purpose of a commitment: the time and
// the input hash of an entry that was not selected are not in the file.
func TestOmittedEntriesStayHidden(t *testing.T) {
	w := newWorld(t)
	_, raw := w.valid(t)
	for _, n := range []int{3, 5, 6} { // positions of the commitments
		e := w.entries[n-1]
		for _, hidden := range []string{e.Time, e.InputSHA256} {
			if bytes.Contains(raw, []byte(hidden)) {
				t.Errorf("entry %d leaks %q", n, hidden)
			}
		}
	}
}
