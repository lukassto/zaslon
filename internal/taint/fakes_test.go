package taint

import (
	"errors"
	"io/fs"
	"testing"
	"testing/fstest"
	"time"
)

// fakeFS is a FS whose single operations can be made to fail.
type fakeFS struct {
	FS
	lstat   func(name string) (fs.FileInfo, error)
	mkdir   error
	touch   error
	remove  error
	readDir error
	replace error
}

func (f *fakeFS) Lstat(name string) (fs.FileInfo, error) {
	if f.lstat != nil {
		return f.lstat(name)
	}
	return f.FS.Lstat(name)
}

func (f *fakeFS) MkdirAll(dir string, perm fs.FileMode) error {
	if f.mkdir != nil {
		return f.mkdir
	}
	return f.FS.MkdirAll(dir, perm)
}

func (f *fakeFS) Touch(name string, at time.Time) error {
	if f.touch != nil {
		return f.touch
	}
	return f.FS.Touch(name, at)
}

func (f *fakeFS) Remove(name string) error {
	if f.remove != nil {
		return f.remove
	}
	return f.FS.Remove(name)
}

func (f *fakeFS) ReadDir(name string) ([]fs.DirEntry, error) {
	if f.readDir != nil {
		return nil, f.readDir
	}
	return f.FS.ReadDir(name)
}

func (f *fakeFS) ReplaceFile(dir, prefix, name string, data []byte) error {
	if f.replace != nil {
		return f.replace
	}
	return f.FS.ReplaceFile(dir, prefix, name, data)
}

// fixedTrust returns one reason for every directory.
type fixedTrust string

func (f fixedTrust) Reason(fs.FileInfo) string { return string(f) }

func storeWith(t *testing.T, mutate func(*fakeFS)) *Store {
	t.Helper()
	base := newStore(t)
	f := &fakeFS{FS: base.deps.FS}
	mutate(f)
	base.deps.FS = f
	return base
}

func TestFilesystemFailuresSurface(t *testing.T) {
	boom := errors.New("boom")
	src := Source{Kind: "k", Ref: "r", Tier: TierSemi}
	t.Run("write", func(t *testing.T) {
		s := storeWith(t, func(f *fakeFS) { f.replace = boom })
		if err := s.Mark("s", src); !errors.Is(err, boom) {
			t.Errorf("err = %v", err)
		}
	})
	t.Run("touch", func(t *testing.T) {
		s := storeWith(t, func(*fakeFS) {})
		if err := s.Mark("s", src); err != nil {
			t.Fatal(err)
		}
		s.deps.FS.(*fakeFS).touch = boom
		if err := s.Mark("s", src); !errors.Is(err, boom) {
			t.Errorf("err = %v", err)
		}
	})
	t.Run("unreadable state", func(t *testing.T) {
		s := storeWith(t, func(f *fakeFS) {
			f.lstat = func(string) (fs.FileInfo, error) { return nil, fs.ErrPermission }
		})
		if err := s.Mark("s", src); !errors.Is(err, fs.ErrPermission) {
			t.Errorf("Mark err = %v", err)
		}
		if st, err := s.Get("s"); err == nil || !st.Tainted {
			t.Errorf("Get must fail closed: %+v, %v", st, err)
		}
	})
	t.Run("clear", func(t *testing.T) {
		s := storeWith(t, func(f *fakeFS) { f.remove = boom })
		if err := s.Clear("s"); !errors.Is(err, boom) {
			t.Errorf("err = %v", err)
		}
	})
	t.Run("prune list", func(t *testing.T) {
		s := storeWith(t, func(f *fakeFS) { f.readDir = boom })
		if _, err := s.Prune(time.Hour); !errors.Is(err, boom) {
			t.Errorf("err = %v", err)
		}
	})
	t.Run("prune remove", func(t *testing.T) {
		s := storeWith(t, func(*fakeFS) {})
		if err := s.Mark("s", src); err != nil {
			t.Fatal(err)
		}
		s.deps.FS.(*fakeFS).remove = boom
		s.deps.Clock = clockFunc(func() time.Time { return time.Now().Add(48 * time.Hour) })
		if n, err := s.Prune(time.Hour); n != 0 || !errors.Is(err, boom) {
			t.Errorf("Prune = %d, %v", n, err)
		}
	})
}

func TestNewReportsUnsafeAndUncreatableDirectories(t *testing.T) {
	cfg := defaults
	base := SystemDeps(cfg)
	boom := errors.New("boom")
	deps := base
	deps.Trust = fixedTrust("other-user")
	if _, err := New(t.TempDir(), cfg, deps); !errors.Is(err, ErrUnsafeDir) {
		t.Errorf("foreign directory: %v", err)
	}
	deps = base
	deps.FS = &fakeFS{FS: base.FS, mkdir: boom, lstat: func(string) (fs.FileInfo, error) { return nil, fs.ErrNotExist }}
	if _, err := New("/nowhere/state", cfg, deps); !errors.Is(err, boom) {
		t.Errorf("mkdir failure: %v", err)
	}
	if _, err := New("/nowhere/state", Config{}, deps); err == nil {
		t.Error("an unvalidated configuration must be refused")
	}
	if _, err := New("", cfg, deps); err == nil {
		t.Error("an empty directory must be refused")
	}
}

func TestDirectoryThatIsAFileIsUnsafe(t *testing.T) {
	cfg := defaults
	deps := SystemDeps(cfg)
	deps.FS = &fakeFS{FS: deps.FS, lstat: func(string) (fs.FileInfo, error) {
		return fstest.MapFS{"f": {Data: []byte("x")}}.Stat("f")
	}}
	if _, err := New("/x", cfg, deps); !errors.Is(err, ErrUnsafeDir) {
		t.Errorf("err = %v", err)
	}
}

func TestSentinelsReadWell(t *testing.T) {
	if got := ErrCorrupt.Error(); got != "taint: corrupt state file" {
		t.Errorf("text = %q", got)
	}
	if got := (&Error{"unknown id"}).Error(); got != "unknown id" {
		t.Errorf("an unknown id must render as itself, got %q", got)
	}
}
