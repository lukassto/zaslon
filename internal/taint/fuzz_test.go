package taint

import (
	"os"
	"testing"
)

// FuzzTaintLoad feeds arbitrary bytes to the state loader as if they were a
// state file. The file is attacker writable in the worst case, so the loader
// must never panic and every outcome must be fail closed: either a valid
// state, or an error with a tainted untrusted result from Get.
func FuzzTaintLoad(f *testing.F) {
	seeds := []string{
		"",
		"null",
		"{}",
		`{"v":1,"tainted":false,"tier":0,"sources":[]}`,
		`{"v":1,"tainted":true,"tier":2,"sources":[{"kind":"web","ref":"h","tier":2,"at":"2026-12-01T10:00:00Z"}]}`,
		`{"v":1,"tainted":true,"tier":99}`,
		`{"v":2}`,
		`{"v":1,"tainted":true,"tier":1,"sources":[{"kind":1}]}`,
		"\xff\xfe\x00",
		`[`,
	}
	for _, s := range seeds {
		f.Add([]byte(s))
	}
	dir := f.TempDir()
	s, err := Open(dir)
	if err != nil {
		f.Fatal(err)
	}
	path := s.path("fuzz")
	f.Fuzz(func(t *testing.T, data []byte) {
		if err := os.WriteFile(path, data, 0o600); err != nil {
			t.Fatal(err)
		}
		st, err := s.Get("fuzz")
		if err != nil {
			if !st.Tainted || st.Tier != TierUntrusted {
				t.Fatalf("error without fail closed state: %+v, %v", st, err)
			}
			return
		}
		if st.Tier < TierTrusted || st.Tier > TierUntrusted || len(st.Sources) > maxSources {
			t.Fatalf("accepted an out of range state: %+v", st)
		}
		if !st.Tainted && (st.Tier != TierTrusted || len(st.Sources) != 0) {
			t.Fatalf("clean state with content: %+v", st)
		}
		// Whatever was accepted must survive another Mark without error.
		if err := s.Mark("fuzz", Source{Kind: "k", Ref: "r", Tier: TierSemi}); err != nil {
			t.Fatalf("mark on accepted state: %v", err)
		}
	})
}
