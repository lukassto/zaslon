package settings

import (
	"io/fs"
	"path"
	"testing"
	"time"

	"github.com/lukassto/zaslon/internal/osfs"
)

// testMgr is a Manager on the real disk, the tests work in temporary
// directories.
func testMgr(tb testing.TB) *Manager {
	tb.Helper()
	m, err := NewManager(osfs.FS{}, nil)
	if err != nil {
		tb.Fatal(err)
	}
	return m
}

func scopeNotesOf(scope Scope, opts Options) []string {
	c := MustDefaults()
	return c.scopeNotes(scope, opts, "/dir")
}

// fakeFS is an in-memory FileSystem with fault injection by path and
// operation, for the paths the real disk cannot reach.
type fakeFS struct {
	files map[string][]byte
	modes map[string]fs.FileMode
	dirs  map[string]fs.FileMode
	links map[string]string
	// fail maps "op:path" to the error that operation returns.
	fail  map[string]error
	calls []string
}

func newFakeFS() *fakeFS {
	return &fakeFS{
		files: map[string][]byte{}, modes: map[string]fs.FileMode{}, dirs: map[string]fs.FileMode{},
		links: map[string]string{}, fail: map[string]error{},
	}
}

func (f *fakeFS) put(path, content string, mode fs.FileMode) *fakeFS {
	f.files[path], f.modes[path] = []byte(content), mode
	return f
}

func (f *fakeFS) injected(op, path string) error {
	f.calls = append(f.calls, op+":"+path)
	return f.fail[op+":"+path]
}

type fakeInfo struct {
	name string
	mode fs.FileMode
	size int
}

func (i fakeInfo) Name() string       { return i.name }
func (i fakeInfo) Size() int64        { return int64(i.size) }
func (i fakeInfo) Mode() fs.FileMode  { return i.mode }
func (i fakeInfo) ModTime() time.Time { return time.Time{} }
func (i fakeInfo) IsDir() bool        { return i.mode.IsDir() }
func (i fakeInfo) Sys() any           { return nil }

func (f *fakeFS) ReadFile(p string) ([]byte, error) {
	if err := f.injected("read", p); err != nil {
		return nil, err
	}
	data, ok := f.files[p]
	if !ok {
		return nil, fs.ErrNotExist
	}
	return data, nil
}

func (f *fakeFS) ReadDir(p string) ([]fs.DirEntry, error) {
	if err := f.injected("readdir", p); err != nil {
		return nil, err
	}
	return nil, fs.ErrNotExist
}

func (f *fakeFS) Stat(p string) (fs.FileInfo, error) {
	if err := f.injected("stat", p); err != nil {
		return nil, err
	}
	if m, ok := f.dirs[p]; ok {
		return fakeInfo{path.Base(p), m | fs.ModeDir, 0}, nil
	}
	if m, ok := f.modes[p]; ok {
		return fakeInfo{path.Base(p), m, len(f.files[p])}, nil
	}
	return nil, fs.ErrNotExist
}

func (f *fakeFS) Lstat(p string) (fs.FileInfo, error) { return f.Stat(p) }

func (f *fakeFS) EvalSymlinks(p string) (string, error) {
	if err := f.injected("eval", p); err != nil {
		return "", err
	}
	if to, ok := f.links[p]; ok {
		return to, nil
	}
	return p, nil
}

func (f *fakeFS) MkdirAll(p string, perm fs.FileMode) error {
	if err := f.injected("mkdir", p); err != nil {
		return err
	}
	f.dirs[p] = perm
	return nil
}

func (f *fakeFS) WriteFile(p string, data []byte, perm fs.FileMode) error {
	if err := f.injected("write", p); err != nil {
		return err
	}
	f.files[p], f.modes[p] = data, perm
	return nil
}

func (f *fakeFS) WriteFileExcl(p string, data []byte, perm fs.FileMode) error {
	if err := f.injected("excl", p); err != nil {
		return err
	}
	if _, ok := f.files[p]; ok {
		return fs.ErrExist
	}
	f.files[p], f.modes[p] = data, perm
	return nil
}

func (f *fakeFS) CanWrite(p string) error { return f.injected("canwrite", p) }

func fakeMgr(tb testing.TB, f *fakeFS) *Manager {
	tb.Helper()
	m, err := NewManager(f, func() time.Time { return fixedNow })
	if err != nil {
		tb.Fatal(err)
	}
	return m
}
