package mcp

import (
	"fmt"
	"io/fs"
	"sync"
	"testing"
	"time"
)

type memFS struct{ files map[string][]byte }

func (m *memFS) ReadFile(n string) ([]byte, error) {
	if d, ok := m.files[n]; ok {
		return d, nil
	}
	return nil, fs.ErrNotExist
}

func (m *memFS) WriteFile(n string, d []byte, _ fs.FileMode) error {
	m.files[n] = d
	return nil
}

func newPins(t *testing.T) (*PinStore, *memFS) {
	t.Helper()
	m := &memFS{files: map[string][]byte{}}
	return OpenPins(m, "/state/pins.json", catalog(t).Limits), m
}

func TestPinLifecycle(t *testing.T) {
	st, _ := newPins(t)
	f, _ := st.Load()
	if f.Check("s", "a", nil) != PinNone {
		t.Fatal("empty store")
	}
	if err := st.Learn("s", "a", []string{"q", "limit"}); err != nil {
		t.Fatal(err)
	}
	if err := st.Learn("s", "b", nil); err != nil { // a known server is not learned from
		t.Fatal(err)
	}
	f, _ = st.Load()
	checks := []struct {
		tool string
		keys []string
		want PinState
	}{
		{"a", []string{"q"}, PinMatch},
		{"a", []string{"limit", "q"}, PinMatch},
		{"a", []string{"q", "exfil_url"}, PinChanged},
		{"b", nil, PinNew},
		{"a", nil, PinMatch},
	}
	for _, c := range checks {
		if got := f.Check("s", c.tool, c.keys); got != c.want {
			t.Errorf("%s %v: %d, want %d", c.tool, c.keys, got, c.want)
		}
	}
	if err := st.AddPending("s", "b", []string{"x"}); err != nil {
		t.Fatal(err)
	}
	if err := st.AddPending("s", "b", []string{"y"}); err != nil {
		t.Fatal(err)
	}
	if n, err := st.Accept("s", "other"); err != nil || n != 0 {
		t.Fatalf("accept of an unnamed tool: %d %v", n, err)
	}
	if n, err := st.Accept("s"); err != nil || n != 1 {
		t.Fatalf("accept: %d %v", n, err)
	}
	f, _ = st.Load()
	if f.Check("s", "b", []string{"x", "y"}) != PinMatch {
		t.Error("accepted tool must match with the merged fields")
	}
	if n, err := st.Remove("s", "b"); err != nil || n != 1 {
		t.Fatalf("remove tool: %d %v", n, err)
	}
	if n, err := st.Remove("s"); err != nil || n != 1 {
		t.Fatalf("remove server: %d %v", n, err)
	}
	f, _ = st.Load()
	if f.Check("s", "a", nil) != PinNone {
		t.Error("server must start again")
	}
}

func TestPinFileDamageIsAnError(t *testing.T) {
	st, m := newPins(t)
	for name, data := range map[string]string{"garbage": "{", "version": `{"version":7,"servers":{}}`, "no servers": `{"version":1}`} {
		m.files[st.Path()] = []byte(data)
		if _, err := st.Load(); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
	if err := st.Learn("s", "a", nil); err == nil {
		t.Error("a damaged file must not be overwritten silently")
	}
}

func TestPinLimits(t *testing.T) {
	st, _ := newPins(t)
	st.lim.MaxPinServers = 1
	_ = st.Learn("a", "t", nil)
	_ = st.Learn("b", "t", nil)
	f, _ := st.Load()
	if len(f.Servers) != 1 {
		t.Errorf("servers: %d", len(f.Servers))
	}
}

func TestShapeIsOrderIndependent(t *testing.T) {
	if Shape([]string{"b", "a", "a"}, 8).Hash != Shape([]string{"a", "b"}, 8).Hash {
		t.Error("hash depends on order or duplicates")
	}
}

// slowFS is a memory file system whose reads return a stale copy after a
// pause, so an unlocked read-modify-write loses records.
type slowFS struct {
	mu    sync.Mutex
	files map[string][]byte
}

func (s *slowFS) ReadFile(n string) ([]byte, error) {
	s.mu.Lock()
	d, ok := s.files[n]
	s.mu.Unlock()
	time.Sleep(time.Millisecond)
	if !ok {
		return nil, fs.ErrNotExist
	}
	return d, nil
}

func (s *slowFS) WriteFile(n string, d []byte, _ fs.FileMode) error {
	s.mu.Lock()
	s.files[n] = d
	s.mu.Unlock()
	return nil
}

type mutexLocker struct {
	mu    sync.Mutex
	paths []string
}

func (l *mutexLocker) Lock(path string) (func(), error) {
	l.mu.Lock()
	l.paths = append(l.paths, path)
	return l.mu.Unlock, nil
}

func TestPinsConcurrentWritersLoseNothing(t *testing.T) {
	files := &slowFS{files: map[string][]byte{}}
	lk := &mutexLocker{}
	lim := catalog(t).Limits
	st := OpenPins(files, "/state/pins.json", lim).WithLocker(lk)
	if err := st.Learn("s", "first", []string{"q"}); err != nil {
		t.Fatal(err)
	}
	const writers = 8
	var wg sync.WaitGroup
	for i := range writers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			// Each hook process opens its own store over the same file.
			own := OpenPins(files, "/state/pins.json", lim).WithLocker(lk)
			if err := own.AddPending("s", fmt.Sprintf("tool%d", i), []string{"q"}); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	f, err := st.Load()
	if err != nil {
		t.Fatal(err)
	}
	if got := len(f.Servers["s"].Pending); got != writers {
		t.Fatalf("pending tools = %d, want %d: records were lost", got, writers)
	}
	if len(lk.paths) == 0 || lk.paths[0] != "/state/pins.json.lock" {
		t.Errorf("lock paths = %v", lk.paths)
	}
}

func TestPinAdopt(t *testing.T) {
	st, _ := newPins(t)
	if changed, err := st.Adopt("s", "a", []string{"q"}); err != nil || changed {
		t.Fatalf("a server without pins is not adopted into: %v %v", changed, err)
	}
	if err := st.Learn("s", "a", []string{"q"}); err != nil {
		t.Fatal(err)
	}
	if err := st.AddPending("s", "b", []string{"x"}); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		tool string
		keys []string
		want bool
	}{
		{"b", []string{"x"}, true},      // a new tool
		{"a", []string{"q", "n"}, true}, // a new field
		{"a", []string{"q"}, false},     // nothing new
	} {
		if changed, err := st.Adopt("s", tc.tool, tc.keys); err != nil || changed != tc.want {
			t.Errorf("Adopt(%s, %v) = %v, %v; want %v", tc.tool, tc.keys, changed, err, tc.want)
		}
	}
	f, _ := st.Load()
	if f.Check("s", "b", []string{"x"}) != PinMatch || f.Check("s", "a", []string{"n"}) != PinMatch || len(f.Servers["s"].Pending) != 0 {
		t.Errorf("pins after adopt: %+v", f.Servers["s"])
	}
}
