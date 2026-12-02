package anchor

import (
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/lukassto/zaslon/internal/audit"
)

func appendMany(t *testing.T, l *audit.Log, from, to int) {
	t.Helper()
	for i := from; i < to; i++ {
		e := audit.Entry{Event: "post", Tool: "Bash", Reason: "ran", ToolUse: "toolu_" + strconv.Itoa(i)}
		if err := l.Append(e); err != nil {
			t.Fatal(err)
		}
	}
}

func scanChain(t *testing.T, path string, anchors []Anchor) (audit.Report, *Collector) {
	t.Helper()
	coll := NewCollector(anchors)
	rep, err := audit.Scan(path, coll.Visit)
	if err != nil {
		t.Fatal(err)
	}
	return rep, coll
}

// TestRotationVerifyAndAnchor writes enough entries to rotate the log several
// times and proves that a verification walks all files as one chain, that an
// anchor made before a rotation still holds after it, that an anchor made
// after it counts the whole chain, and that damage in a rotated file or a
// missing rotated file is found.
func TestRotationVerifyAndAnchor(t *testing.T) {
	cfg, err := audit.DefaultConfig()
	if err != nil {
		t.Fatal(err)
	}
	cfg.Rotation.MaxBytes = 2000
	path := filepath.Join(t.TempDir(), "state", "audit.jsonl")
	l, err := audit.New(path, cfg, audit.SystemDeps(cfg))
	if err != nil {
		t.Fatal(err)
	}
	appendMany(t, l, 0, 5)
	rep, _ := scanChain(t, path, nil)
	acfg, err := DefaultConfig()
	if err != nil {
		t.Fatal(err)
	}
	first, err := Make(acfg, Head{Count: rep.Entries, Hash: rep.LastHash}, audit.Genesis, t0, nil)
	if err != nil {
		t.Fatal(err)
	}

	appendMany(t, l, 5, 60)
	rotatedFiles, err := cfg.RotatedFiles(path)
	if err != nil || len(rotatedFiles) < 2 {
		t.Fatalf("expected several rotations, got %v (%v)", rotatedFiles, err)
	}
	if fi, _ := os.Stat(path); fi.Size() > cfg.Rotation.MaxBytes+1000 {
		t.Errorf("live log is %d bytes, the cap is %d", fi.Size(), cfg.Rotation.MaxBytes)
	}
	rep, coll := scanChain(t, path, []Anchor{first})
	if !rep.OK || rep.Files != len(rotatedFiles)+1 || !rep.StartsChain || rep.Entries < 60 {
		t.Fatalf("chain report = %+v", rep)
	}
	if res := Check([]Anchor{first}, coll, ""); !res.OK() {
		t.Fatalf("anchor from before the rotations: %+v", res.Problems)
	}

	second, err := Make(acfg, Head{Count: rep.Entries, Hash: rep.LastHash}, first.Hash, t0, nil)
	if err != nil {
		t.Fatal(err)
	}
	appendMany(t, l, 60, 70)
	rep, coll = scanChain(t, path, []Anchor{first, second})
	if res := Check([]Anchor{first, second}, coll, ""); !rep.OK || !res.OK() {
		t.Fatalf("anchors after more rotations: %+v %+v", rep, res.Problems)
	}

	// A file taken out of the middle breaks the link at the file after it.
	// The oldest file taken away only makes the chain start later, which the
	// report shows and an anchor catches as a short chain.
	if err := os.Rename(rotatedFiles[1], rotatedFiles[1]+".gone"); err != nil {
		t.Fatal(err)
	}
	rep, _ = scanChain(t, path, nil)
	if rep.OK || rep.BadFile != rotatedFiles[2] {
		t.Errorf("a missing rotated file must break the chain: %+v", rep)
	}
	if err := os.Rename(rotatedFiles[1]+".gone", rotatedFiles[1]); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(rotatedFiles[0], rotatedFiles[0]+".gone"); err != nil {
		t.Fatal(err)
	}
	rep, coll = scanChain(t, path, []Anchor{first, second})
	if !rep.OK || rep.StartsChain {
		t.Errorf("without the oldest file the chain must be intact but start late: %+v", rep)
	}
	if res := Check([]Anchor{first, second}, coll, ""); res.OK() {
		t.Error("anchors must notice that the oldest file is gone")
	}
	if err := os.Rename(rotatedFiles[0]+".gone", rotatedFiles[0]); err != nil {
		t.Fatal(err)
	}

	// An edit inside a rotated file is found, with its file named.
	raw, err := os.ReadFile(rotatedFiles[0])
	if err != nil {
		t.Fatal(err)
	}
	raw[len(raw)/2] ^= 1
	if err := os.WriteFile(rotatedFiles[0], raw, 0o600); err != nil {
		t.Fatal(err)
	}
	rep, _ = scanChain(t, path, nil)
	if rep.OK || rep.BadFile != rotatedFiles[0] {
		t.Errorf("an edited rotated file must be found: %+v", rep)
	}
}
