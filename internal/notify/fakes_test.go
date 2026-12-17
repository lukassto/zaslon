package notify

import (
	"context"
	"io/fs"
	"path"
	"runtime"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"
)

// memFS is an in-memory FS with modes and modification times.
type memFS struct {
	mu    sync.Mutex
	files map[string]*memFile
	now   func() time.Time
}

type memFile struct {
	data []byte
	mode fs.FileMode
	mod  time.Time
}

func newMemFS(now func() time.Time) *memFS {
	return &memFS{files: map[string]*memFile{}, now: now}
}

func (m *memFS) ReadFile(name string) ([]byte, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	f, ok := m.files[name]
	if !ok {
		return nil, &fs.PathError{Op: "read", Path: name, Err: fs.ErrNotExist}
	}
	return append([]byte(nil), f.data...), nil
}

func (m *memFS) WriteFile(name string, data []byte, perm fs.FileMode) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.files[name] = &memFile{data: append([]byte(nil), data...), mode: perm, mod: m.now()}
	return nil
}

func (m *memFS) WriteFileExcl(name string, data []byte, perm fs.FileMode) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.files[name]; ok {
		return &fs.PathError{Op: "create", Path: name, Err: fs.ErrExist}
	}
	m.files[name] = &memFile{data: append([]byte(nil), data...), mode: perm, mod: m.now()}
	return nil
}

func (m *memFS) MkdirAll(string, fs.FileMode) error { return nil }

func (m *memFS) Remove(name string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.files[name]; !ok {
		return &fs.PathError{Op: "remove", Path: name, Err: fs.ErrNotExist}
	}
	delete(m.files, name)
	return nil
}

func (m *memFS) Stat(name string) (fs.FileInfo, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	f, ok := m.files[name]
	if !ok {
		return nil, &fs.PathError{Op: "stat", Path: name, Err: fs.ErrNotExist}
	}
	return memInfo{name: path.Base(name), f: f}, nil
}

func (m *memFS) ReadDir(name string) ([]fs.DirEntry, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []fs.DirEntry
	for p, f := range m.files {
		if path.Dir(p) == strings.TrimSuffix(name, "/") {
			out = append(out, fs.FileInfoToDirEntry(memInfo{name: path.Base(p), f: f}))
		}
	}
	if len(out) == 0 {
		return nil, &fs.PathError{Op: "readdir", Path: name, Err: fs.ErrNotExist}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name() < out[j].Name() })
	return out, nil
}

// names lists the file names below dir.
func (m *memFS) names(dir string) []string {
	var out []string
	m.mu.Lock()
	defer m.mu.Unlock()
	for p := range m.files {
		if path.Dir(p) == dir {
			out = append(out, path.Base(p))
		}
	}
	sort.Strings(out)
	return out
}

type memInfo struct {
	name string
	f    *memFile
}

func (i memInfo) Name() string       { return i.name }
func (i memInfo) Size() int64        { return int64(len(i.f.data)) }
func (i memInfo) Mode() fs.FileMode  { return i.f.mode }
func (i memInfo) ModTime() time.Time { return i.f.mod }
func (i memInfo) IsDir() bool        { return false }
func (i memInfo) Sys() any           { return nil }

// clock is a settable clock.
type clock struct{ t time.Time }

func (c *clock) Now() time.Time          { return c.t }
func (c *clock) Advance(d time.Duration) { c.t = c.t.Add(d) }

func newClock() *clock { return &clock{t: time.Date(2026, 12, 11, 14, 30, 0, 0, time.UTC)} }

// fakeTransport answers from a function and records the requests.
type fakeTransport struct {
	mu       sync.Mutex
	requests []Request
	answer   func(Request) (Response, error)
}

func (f *fakeTransport) Do(_ context.Context, r Request) (Response, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.requests = append(f.requests, r)
	if f.answer == nil {
		return Response{Status: 200}, nil
	}
	return f.answer(r)
}

// fakeRunner records the programs it was asked to start.
type fakeRunner struct {
	calls []string
	stdin [][]byte
	out   string
	err   error
}

func (f *fakeRunner) Run(_ context.Context, name string, args []string, stdin []byte) ([]byte, error) {
	f.calls = append(f.calls, name+" "+strings.Join(args, " "))
	f.stdin = append(f.stdin, stdin)
	return []byte(f.out), f.err
}

// counterRand is a deterministic random source.
type counterRand struct{ n byte }

func (c *counterRand) Read(p []byte) (int, error) {
	for i := range p {
		c.n++
		p[i] = c.n
	}
	return len(p), nil
}

func mustConfig(t *testing.T) Config {
	t.Helper()
	cfg, err := DefaultConfig()
	if err != nil {
		t.Fatal(err)
	}
	return cfg
}

func mustTexts(t *testing.T) Texts {
	t.Helper()
	tx, err := DefaultTexts()
	if err != nil {
		t.Fatal(err)
	}
	return tx
}

// world is a Sender on fakes.
type world struct {
	t     *testing.T
	cfg   Config
	fs    *memFS
	clk   *clock
	tr    *fakeTransport
	run   *fakeRunner
	set   Settings
	dir   string
	built map[string]int
	rnd   *counterRand
	// digest is the source of the weekly digest, nil for none.
	digest DigestSource
}

const testDir = "/state/notify"

// posixFixtures skips a test whose fixtures fake a POSIX host: slash paths in an
// in-memory file system and a home of /home/p. The checks on Windows paths are in
// settings_windows_test.go.
func posixFixtures(t *testing.T) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the fixtures fake a POSIX host (slash paths, home /home/p)")
	}
}

func newWorld(t *testing.T, settingsYAML string) *world {
	t.Helper()
	posixFixtures(t)
	clk := newClock()
	w := &world{t: t, cfg: mustConfig(t), fs: newMemFS(clk.Now), clk: clk, tr: &fakeTransport{}, run: &fakeRunner{}, dir: testDir, built: map[string]int{}, rnd: &counterRand{}}
	set, err := ParseSettings(w.cfg, []byte(settingsYAML))
	if err != nil {
		t.Fatalf("settings: %v", err)
	}
	w.set = set
	return w
}

func (w *world) outbox() Outbox {
	return Outbox{FS: w.fs, Dir: w.dir + "/outbox", Cfg: w.cfg, Now: w.clk.Now, Rand: w.rnd}
}

func (w *world) sender() Sender {
	secrets := Secrets{Cfg: w.cfg, FS: w.fs, Run: w.run, GOOS: "darwin", Home: "/home/p"}
	deps := Deps{Cfg: w.cfg, Transport: w.tr, Runner: w.run, Secrets: secrets}
	return Sender{
		Cfg: w.cfg, Settings: w.set, Texts: mustTexts(w.t), Outbox: w.outbox(), Now: w.clk.Now,
		State:    StateStore{FS: w.fs, Path: w.dir + "/state.json", Cfg: w.cfg},
		LockPath: w.dir + "/flush.lock", Digest: w.digest,
		Channel: func(name string, spec ChannelSpec) (Channel, error) {
			w.built[name]++
			return Build(spec, deps)
		},
	}
}

func (w *world) flush(announce ...Announcement) Report {
	w.t.Helper()
	rep, err := w.sender().Flush(context.Background(), announce)
	if err != nil {
		w.t.Fatalf("flush: %v", err)
	}
	return rep
}

func (w *world) queue(kind Kind, rule, project string) {
	w.t.Helper()
	if err := w.outbox().Add(kind, rule, project); err != nil {
		w.t.Fatal(err)
	}
}

func (w *world) queued() int { return len(w.fs.names(w.dir + "/outbox")) }
