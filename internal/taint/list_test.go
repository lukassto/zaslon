package taint

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestListAndInspect(t *testing.T) {
	s := newStore(t)
	now := time.Now()
	clock := now
	s.deps.Clock = clockFunc(func() time.Time { return clock })
	if err := s.Mark("old-session", Source{Kind: KindWeb, Ref: "WebFetch", Tier: TierUntrusted}); err != nil {
		t.Fatal(err)
	}
	clock = now.Add(time.Minute)
	if err := s.Mark("new-session", Source{Kind: KindFile, Ref: "outside-project", Tier: TierSemi}); err != nil {
		t.Fatal(err)
	}
	old := filepath.Join(s.dir, SessionID("old-session")+s.cfg.Files.SessionSuffix)
	if err := os.Chtimes(old, now.Add(-time.Hour), now.Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(s.dir, "not-a-session.json"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := s.List()
	if err != nil || len(got) != 2 {
		t.Fatalf("List = %+v, %v", got, err)
	}
	if got[0].ID != SessionID("new-session") || got[0].State.Tier != TierSemi || got[1].ID != SessionID("old-session") || got[1].State.Tier != TierUntrusted {
		t.Errorf("order or content wrong: %+v", got)
	}
	for _, e := range got {
		if strings.Contains(e.ID, "session") || len(e.ID) != 64 || e.Err != nil || e.Modified.IsZero() {
			t.Errorf("entry = %+v", e)
		}
	}
	if e, ok := s.Inspect("old-session"); !ok || e.ID != SessionID("old-session") || len(e.State.Sources) != 1 {
		t.Errorf("Inspect = %+v, %v", e, ok)
	}
	if _, ok := s.Inspect("nobody"); ok {
		t.Error("a session without state has no entry")
	}
}

func TestListShowsDamagedFiles(t *testing.T) {
	s := newStore(t)
	if err := os.WriteFile(s.path("bad"), []byte("{broken"), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := s.List()
	if err != nil || len(got) != 1 || !errors.Is(got[0].Err, ErrCorrupt) || !got[0].State.Tainted || got[0].State.Tier != TierUntrusted {
		t.Fatalf("List = %+v, %v", got, err)
	}
}

func TestListAndInspectFailures(t *testing.T) {
	boom := errors.New("boom")
	s := storeWith(t, func(f *fakeFS) { f.readDir = boom })
	if _, err := s.List(); !errors.Is(err, boom) {
		t.Errorf("List err = %v", err)
	}
	if _, err := s.ClearAll(); !errors.Is(err, boom) {
		t.Errorf("ClearAll err = %v", err)
	}
	s = newStore(t)
	if err := s.Mark("a", Source{Kind: "k", Ref: "r", Tier: TierSemi}); err != nil {
		t.Fatal(err)
	}
	s.deps.FS = &fakeFS{FS: s.deps.FS, lstat: func(string) (fs.FileInfo, error) { return nil, os.ErrPermission }}
	e, ok := s.Inspect("a")
	if !ok || !errors.Is(e.Err, os.ErrPermission) || !e.State.Tainted {
		t.Errorf("Inspect = %+v, %v", e, ok)
	}
}

func TestEntryVanishedIsSkipped(t *testing.T) {
	s := newStore(t)
	if _, ok := s.entry(filepath.Join(s.dir, strings.Repeat("a", 64)+".json")); ok {
		t.Error("a missing file has no entry")
	}
}

func TestClearAll(t *testing.T) {
	s := newStore(t)
	for _, id := range []string{"a", "b", "c"} {
		if err := s.Mark(id, Source{Kind: "k", Ref: "r", Tier: TierSemi}); err != nil {
			t.Fatal(err)
		}
	}
	n, err := s.ClearAll()
	if n != 3 || err != nil {
		t.Fatalf("ClearAll = %d, %v", n, err)
	}
	if st, _ := s.Get("a"); st.Tainted {
		t.Error("state must be gone")
	}
	if n, err := s.ClearAll(); n != 0 || err != nil {
		t.Errorf("second ClearAll = %d, %v", n, err)
	}
}

func TestClearAllRemoveFailure(t *testing.T) {
	boom := errors.New("boom")
	s := newStore(t)
	if err := s.Mark("a", Source{Kind: "k", Ref: "r", Tier: TierSemi}); err != nil {
		t.Fatal(err)
	}
	s.deps.FS = &fakeFS{FS: s.deps.FS, remove: boom}
	if n, err := s.ClearAll(); n != 0 || !errors.Is(err, boom) {
		t.Errorf("ClearAll = %d, %v", n, err)
	}
}
