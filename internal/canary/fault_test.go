package canary

import (
	"errors"
	"io/fs"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/lukassto/zaslon/internal/canary/canarytest"
)

// faultFS fails chosen operations to test rollback and error paths.
type faultFS struct {
	*canarytest.MemFS
	failWrite  string
	failCreate bool
	failRemove string
	failLock   bool
	failMkdir  bool
	failRead   string
}

var errInjected = errors.New("injected")

func (f *faultFS) WriteAtomic(name string, data []byte, perm fs.FileMode) error {
	if f.failWrite != "" && strings.HasSuffix(name, f.failWrite) {
		return errInjected
	}
	return f.MemFS.WriteAtomic(name, data, perm)
}

func (f *faultFS) CreateExcl(name string, data []byte, perm fs.FileMode) error {
	if f.failCreate {
		return errInjected
	}
	return f.MemFS.CreateExcl(name, data, perm)
}

func (f *faultFS) Remove(name string) error {
	if f.failRemove != "" && strings.HasSuffix(name, f.failRemove) {
		return errInjected
	}
	return f.MemFS.Remove(name)
}

func (f *faultFS) Lock(name string) (func(), error) {
	if f.failLock {
		return nil, errInjected
	}
	return f.MemFS.Lock(name)
}

func (f *faultFS) MakeDir(dir string, perm fs.FileMode) error {
	if f.failMkdir {
		return errInjected
	}
	return f.MemFS.MakeDir(dir, perm)
}

func (f *faultFS) ReadRegular(name string, limit int64) ([]byte, error) {
	if f.failRead != "" && strings.HasSuffix(name, f.failRead) {
		return nil, errInjected
	}
	return f.MemFS.ReadRegular(name, limit)
}

func faultEnv(t *testing.T) (*env, *faultFS) {
	t.Helper()
	e := newEnv(t, 1)
	ff := &faultFS{MemFS: e.fs}
	e.store.deps.FS = ff
	return e, ff
}

func TestPlantRollsBackWhenRegistrationFails(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fixtures use POSIX paths (/p, /opt, /work), which are not absolute on Windows")
	}
	e, ff := faultEnv(t)
	ff.failWrite = ".json"
	_, err := e.store.Plant(Spec{Kind: "api-key", Dir: workDir})
	if !Is(err, IDRecordWrite) {
		t.Fatalf("got %v", err)
	}
	if _, ok := e.fs.Content(filepath.Join(workDir, ".api_key")); ok {
		t.Fatal("an unregistered decoy was left behind")
	}
}

func TestPlantErrorPaths(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fixtures use POSIX paths (/p, /opt, /work), which are not absolute on Windows")
	}
	e, ff := faultEnv(t)
	ff.failCreate = true
	if _, err := e.store.Plant(Spec{Kind: "api-key", Dir: workDir}); !Is(err, IDPlantWrite) {
		t.Fatalf("create: %v", err)
	}
	ff.failCreate, ff.failWrite = false, ".gitignore"
	if _, err := e.store.Plant(Spec{Kind: "api-key", Dir: workDir, Name: "n2"}); !Is(err, IDPlantIgnore) {
		t.Fatalf("ignore: %v", err)
	}
	ff.failWrite, ff.failRead = "", ".gitignore"
	e.fs.PutFile(filepath.Join(workDir, ".gitignore"), []byte("x"), 0o644)
	if _, err := e.store.Plant(Spec{Kind: "api-key", Dir: workDir, Name: "n3"}); !Is(err, IDPlantIgnore) {
		t.Fatalf("ignore read: %v", err)
	}
	ff.failRead, ff.failLock = "", true
	if _, err := e.store.Plant(Spec{Kind: "api-key", Dir: workDir}); !Is(err, IDRegistryLock) {
		t.Fatalf("lock: %v", err)
	}
	ff.failLock, ff.failMkdir = false, true
	if _, err := e.store.Plant(Spec{Kind: "api-key", Dir: workDir}); !Is(err, IDRegistryDir) {
		t.Fatalf("mkdir: %v", err)
	}
	if _, err := e.store.Remove(e.cfg.ID.Prefix + strings.Repeat("a", e.cfg.ID.Length)); !Is(err, IDRegistryDir) {
		t.Fatalf("remove mkdir: %v", err)
	}
}

func TestPlantFailsClosedOnRandomFailure(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fixtures use POSIX paths (/p, /opt, /work), which are not absolute on Windows")
	}
	e := newEnv(t, 1)
	e.store.gen = NewGenerator(e.formats, e.cfg, failingReader{})
	if _, err := e.store.Plant(Spec{Kind: "api-key", Dir: workDir}); !Is(err, IDRandomFailed) {
		t.Fatal(err)
	}
	// The kind generates, but the id draw fails.
	e.store.gen = NewGenerator(e.formats, e.cfg, &limitedReader{n: 56, r: newReader(1)})
	if _, err := e.store.Plant(Spec{Kind: "api-key", Dir: workDir}); !Is(err, IDRandomFailed) {
		t.Fatal(err)
	}
}

type limitedReader struct {
	n int
	r *canarytest.Reader
}

func (l *limitedReader) Read(p []byte) (int, error) {
	if l.n < len(p) {
		return 0, errInjected
	}
	l.n -= len(p)
	return l.r.Read(p)
}
