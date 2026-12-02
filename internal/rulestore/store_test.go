package rulestore

import (
	"errors"
	"io/fs"
	"runtime"
	"testing"
	"time"

	"github.com/lukassto/zaslon/internal/policy"
)

type memFS map[string][]byte

func (m memFS) ReadFile(name string) ([]byte, error) {
	d, ok := m[name]
	if !ok {
		return nil, fs.ErrNotExist
	}
	return d, nil
}

func (m memFS) WriteFile(name string, data []byte, _ fs.FileMode) error {
	m[name] = append([]byte(nil), data...)
	return nil
}

// archive builds a bundle of the built-in sources for a version.
func archive(t *testing.T, version string) []byte {
	t.Helper()
	files, err := policy.BundleFiles(version, "", "")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := policy.BundleArchive(files, time.Unix(0, 0))
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func newStore() (Store, memFS) {
	m := memFS{}
	now := time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
	return At(m, "/state", "1.0.0", func() time.Time { return now }), m
}

func TestNothingInstalled(t *testing.T) {
	s, _ := newStore()
	b, st, err := s.Load()
	if b != nil || err != nil || st.Version != "" {
		t.Fatalf("empty store: %v %+v %v", b, st, err)
	}
}

func TestInstallLoadRollbackRollForward(t *testing.T) {
	s, files := newStore()
	if _, err := s.Install(archive(t, "1.1.0")); err != nil {
		t.Fatal(err)
	}
	st, err := s.Install(archive(t, "1.2.0"))
	if err != nil || st.Previous != "1.1.0" {
		t.Fatalf("install: %+v %v", st, err)
	}
	b, _, err := s.Load()
	if err != nil || b.Version() != "1.2.0" {
		t.Fatalf("load: %v %v", b, err)
	}
	st, err = s.Rollback()
	if err != nil || st.Version != "1.1.0" || st.Previous != "1.2.0" {
		t.Fatalf("rollback: %+v %v", st, err)
	}
	if b, _, err := s.Load(); err != nil || b.Version() != "1.1.0" {
		t.Fatalf("after rollback: %v %v", b, err)
	}
	if st, err = s.Rollback(); err != nil || st.Version != "1.2.0" {
		t.Fatalf("roll forward: %+v %v", st, err)
	}
	if len(files) != 3 {
		t.Errorf("files: %d", len(files))
	}
}

func TestRefusesDowngradeSameVersionAndMissingPrevious(t *testing.T) {
	s, _ := newStore()
	if _, err := s.Rollback(); !errors.Is(err, ErrNothingToRollBack) {
		t.Errorf("rollback of nothing: %v", err)
	}
	if _, err := s.Install(archive(t, "1.2.0")); err != nil {
		t.Fatal(err)
	}
	for _, v := range []string{"1.1.0", "1.2.0"} {
		if _, err := s.Install(archive(t, v)); !errors.Is(err, ErrDowngrade) {
			t.Errorf("install %s: %v", v, err)
		}
	}
	if _, err := s.Rollback(); !errors.Is(err, ErrNothingToRollBack) {
		t.Errorf("rollback without previous: %v", err)
	}
}

func TestLoadNoticesDamageAndMismatch(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the fake file system is keyed by POSIX paths")
	}
	s, files := newStore()
	if _, err := s.Install(archive(t, "1.2.0")); err != nil {
		t.Fatal(err)
	}
	files["/state/rules/current.tar.gz"] = archive(t, "1.3.0") // swapped by hand
	if b, _, err := s.Load(); err == nil || b != nil {
		t.Errorf("swapped archive was loaded: %v %v", b, err)
	}
	files["/state/rules/state.json"] = []byte("{")
	if _, _, err := s.Load(); err == nil {
		t.Error("damaged state was accepted")
	}
}

func TestLoadRefusesABundleForAnotherBinary(t *testing.T) {
	s, _ := newStore()
	if _, err := s.Install(archive(t, "1.2.0")); err != nil {
		t.Fatal(err)
	}
	s.Binary = "0.0.1"
	if _, _, err := s.Load(); !errors.Is(err, policy.ErrBundleBinary) {
		t.Errorf("old binary: %v", err)
	}
	if _, err := s.Install(archive(t, "1.9.0")); !errors.Is(err, policy.ErrBundleBinary) {
		t.Errorf("install for old binary: %v", err)
	}
}

func TestNoteAvailable(t *testing.T) {
	s, _ := newStore()
	if err := s.NoteAvailable("1.5.0"); err != nil {
		t.Fatal(err)
	}
	st, ok, err := s.State()
	if err != nil || !ok || st.Available != "1.5.0" || st.CheckedAt.IsZero() {
		t.Fatalf("%+v %v %v", st, ok, err)
	}
	if b, _, err := s.Load(); b != nil || err != nil {
		t.Errorf("a note alone installs nothing: %v %v", b, err)
	}
}
