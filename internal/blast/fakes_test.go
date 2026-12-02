package blast

import (
	"context"
	"errors"
	"io/fs"
	"strings"
	"testing/fstest"
	"time"
)

const (
	modeTree = iota
	modeWide // every directory holds as many files as asked for
	modeLoop // every directory holds one subdirectory, forever
)

// fakeFS serves an in-memory tree and counts every visit, so a test can assert
// that nothing was touched.
type fakeFS struct {
	m      fstest.MapFS
	errs   map[string]error
	visits int
	mode   int
}

func newFakeFS(files map[string]*fstest.MapFile) *fakeFS {
	return &fakeFS{m: fstest.MapFS(files), errs: map[string]error{}}
}

func rel(name string) string { return strings.TrimPrefix(name, "/") }

func (f *fakeFS) Lstat(name string) (fs.FileInfo, error) {
	f.visits++
	if err := f.errs[name]; err != nil {
		return nil, err
	}
	if name == "/" || name == "" {
		return fs.Stat(f.m, ".")
	}
	// MapFS follows no links, so Stat on a link entry reports the link itself.
	return fs.Stat(f.m, rel(name))
}

func (f *fakeFS) ReadDirN(name string, n int) ([]fs.DirEntry, error) {
	f.visits++
	if err := f.errs[name]; err != nil {
		return nil, err
	}
	switch f.mode {
	case modeWide:
		out := make([]fs.DirEntry, n)
		for i := range out {
			out[i] = synth{name: "f", size: 10}
		}
		return out, nil
	case modeLoop:
		return []fs.DirEntry{synth{name: "d", dir: true}}, nil
	}
	dir := rel(name)
	if dir == "" {
		dir = "."
	}
	entries, err := fs.ReadDir(f.m, dir)
	if err != nil {
		return nil, err
	}
	if len(entries) > n {
		entries = entries[:n]
	}
	return entries, nil
}

// synth is a directory entry that needs no backing tree.
type synth struct {
	name string
	dir  bool
	size int64
}

func (s synth) Name() string { return s.name }
func (s synth) IsDir() bool  { return s.dir }
func (s synth) Type() fs.FileMode {
	if s.dir {
		return fs.ModeDir
	}
	return 0
}
func (s synth) Info() (fs.FileInfo, error) { return s, nil }
func (s synth) Size() int64                { return s.size }
func (s synth) Mode() fs.FileMode          { return s.Type() }
func (s synth) ModTime() time.Time         { return time.Time{} }
func (s synth) Sys() any                   { return nil }

// fakeGit answers a fixed output and records the arguments.
type fakeGit struct {
	out       string
	truncated bool
	err       error
	calls     [][]string
	dirs      []string
}

func (g *fakeGit) Run(_ context.Context, dir string, args []string, limit int) ([]byte, bool, error) {
	g.calls = append(g.calls, args)
	g.dirs = append(g.dirs, dir)
	if g.err != nil {
		return nil, false, g.err
	}
	out := []byte(g.out)
	if len(out) > limit {
		return out[:limit], true, nil
	}
	return out, g.truncated, nil
}

var errDenied = errors.New("permission denied")

func testLimits() Limits {
	return Limits{MaxEntries: 100, MaxDepth: 4, MaxGitBytes: 1 << 20, GitCap: 50}
}

func fixedNow() time.Time { return time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC) }
