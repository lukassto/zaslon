package canarytest

import (
	"fmt"
	"io/fs"
	"path"
	"sort"
	"sync"
)

// maxLinkDepth bounds symlink resolution so a link loop ends in an error.
const maxLinkDepth = 16

type entryKind int

const (
	kindFile entryKind = iota
	kindDir
	kindLink
)

type entry struct {
	kind   entryKind
	data   []byte
	perm   fs.FileMode
	target string
}

// MemFS is an in-memory file system that satisfies the canary FS port. It
// models what the tests need: files with modes, directories, symlinks, and
// locks. Paths are slash separated absolute paths as the host would give them.
type MemFS struct {
	mu      sync.Mutex
	entries map[string]*entry
	locks   map[string]*sync.Mutex
	// Unsafe lists directories CheckDir rejects, to test an untrusted state directory.
	Unsafe map[string]bool
}

// NewMemFS returns a file system holding only the root directory.
func NewMemFS() *MemFS {
	return &MemFS{
		entries: map[string]*entry{"/": {kind: kindDir, perm: 0o755}},
		locks:   map[string]*sync.Mutex{},
		Unsafe:  map[string]bool{},
	}
}

// PutDir creates a directory and its parents.
func (m *MemFS) PutDir(dir string, perm fs.FileMode) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.mkdirs(dir, perm)
}

// PutFile writes a file, replacing whatever is at name.
func (m *MemFS) PutFile(name string, data []byte, perm fs.FileMode) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.mkdirs(path.Dir(name), 0o755)
	m.entries[name] = &entry{kind: kindFile, data: append([]byte(nil), data...), perm: perm}
}

// PutLink creates a symlink at name pointing to target.
func (m *MemFS) PutLink(name, target string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.mkdirs(path.Dir(name), 0o755)
	m.entries[name] = &entry{kind: kindLink, target: target}
}

// Content returns the bytes of a file and whether it exists.
func (m *MemFS) Content(name string) ([]byte, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	e, ok := m.entries[name]
	if !ok || e.kind != kindFile {
		return nil, false
	}
	return append([]byte(nil), e.data...), true
}

// Perm returns the mode of a file or directory and whether it exists.
func (m *MemFS) Perm(name string) (fs.FileMode, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	e, ok := m.entries[name]
	if !ok {
		return 0, false
	}
	return e.perm, true
}

// Names lists the entry names of a directory, sorted.
func (m *MemFS) Names(dir string) []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.names(dir)
}

func (m *MemFS) names(dir string) []string {
	var out []string
	for p := range m.entries {
		if p != dir && path.Dir(p) == dir {
			out = append(out, path.Base(p))
		}
	}
	sort.Strings(out)
	return out
}

func (m *MemFS) mkdirs(dir string, perm fs.FileMode) {
	for d := dir; ; d = path.Dir(d) {
		if _, ok := m.entries[d]; ok {
			break
		}
		m.entries[d] = &entry{kind: kindDir, perm: perm}
		if d == path.Dir(d) {
			break
		}
	}
}

func notExist(op, name string) error {
	return fmt.Errorf("%s %s: %w", op, name, fs.ErrNotExist)
}
