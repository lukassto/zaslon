package canary

import (
	"strings"
	"testing"
)

// FuzzMatch feeds arbitrary text to the matcher. It must never panic, never
// exceed the hit cap, and never put a value into a hit.
func FuzzMatch(f *testing.F) {
	entries, mats := entriesFor(f, 5)
	cfg := mustConfig(f)
	m := newMatcher(entries, cfg)
	for _, mat := range mats {
		f.Add(string(mat.Content))
		f.Add("echo '" + strings.Join(strings.Split(mat.Anchors[0], ""), "' '") + "'")
	}
	for _, seed := range []string{"", "%", "%zz%4", "\"'\\\n", "AKIA", strings.Repeat("%41", 50)} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, text string) {
		hits := m.Match(text)
		if len(hits) > cfg.Limits.MaxHits {
			t.Fatalf("%d hits exceed the cap", len(hits))
		}
		for _, h := range hits {
			for _, mat := range mats {
				for _, a := range mat.Anchors {
					if strings.Contains(h.CanaryID+h.Ref+h.Kind+h.Form+h.View, a) {
						t.Fatal("a hit carries an anchor")
					}
				}
			}
		}
	})
}

// FuzzDecodeRecord feeds arbitrary bytes to the registry loader, as if a record
// file had been tampered with. It must never panic, and what it accepts must
// satisfy every invariant the matcher relies on.
func FuzzDecodeRecord(f *testing.F) {
	cfg := mustConfig(f)
	good := generate(f, "env-bundle", 3)
	rec := record{
		Version: recordVersion, ID: "cn_" + strings.Repeat("a", 10), Kind: "env-bundle",
		Path: "/w/.env.local", Hash: refHash(good.Anchors, cfg.Hash.Length),
		CreatedAt: testTime(), FileSum: fileSum(good.Content), Anchors: good.Anchors,
	}
	data, err := encodeRecord(rec)
	if err != nil {
		f.Fatal(err)
	}
	for _, seed := range [][]byte{data, nil, []byte("{}"), []byte("null"), []byte("["), data[:len(data)/2], append(append([]byte{}, data...), '{')} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, in []byte) {
		r, err := decodeRecord(in, cfg)
		if err != nil {
			return
		}
		if !cfg.validID(r.ID) || r.Hash != refHash(r.Anchors, cfg.Hash.Length) || !isAbsClean(r.Path) {
			t.Fatalf("accepted an invalid record: %+v", r.canary())
		}
		for _, a := range r.Anchors {
			if strings.ContainsAny(a, cfg.Match.StripChars) || len(a) < cfg.Match.MinNeedleLength {
				t.Fatal("accepted an unusable anchor")
			}
		}
		_ = newMatcher([]entry{{canary: r.canary(), anchors: r.Anchors}}, cfg).Match("probe")
	})
}

// FuzzParseFormats checks that hostile formats never panic and, if accepted,
// generate decoys that keep every invariant.
func FuzzParseFormats(f *testing.F) {
	cfg := mustConfig(f)
	f.Add(formatsYAML)
	f.Add([]byte("version: 1\nkinds: {}\n"))
	f.Fuzz(func(t *testing.T, data []byte) {
		formats, err := ParseFormats(data, cfg)
		if err != nil {
			return
		}
		for _, kind := range formats.KindNames() {
			g := NewGenerator(formats, cfg, &limitedReader{n: 1 << 20, r: newReader(1)})
			if _, err := g.Generate(kind); err != nil {
				t.Fatalf("accepted formats fail to generate %s: %v", kind, err)
			}
		}
	})
}
