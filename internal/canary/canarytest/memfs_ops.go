package canarytest

import (
	"fmt"
	"io/fs"
	"path"
	"sync"
)

// EvalSymlinks resolves every symlink in name.
func (m *MemFS) EvalSymlinks(name string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.resolve(path.Clean(name), 0)
}

func (m *MemFS) resolve(name string, depth int) (string, error) {
	if depth > maxLinkDepth {
		return "", fmt.Errorf("resolve %s: too many links", name)
	}
	if name == "/" {
		return name, nil
	}
	parent, err := m.resolve(path.Dir(name), depth)
	if err != nil {
		return "", err
	}
	full := path.Join(parent, path.Base(name))
	e, ok := m.entries[full]
	if !ok {
		return "", notExist("resolve", name)
	}
	if e.kind != kindLink {
		return full, nil
	}
	target := e.target
	if !path.IsAbs(target) {
		target = path.Join(parent, target)
	}
	return m.resolve(path.Clean(target), depth+1)
}

// ReadRegular reads a regular file, refusing symlinks and oversized files.
func (m *MemFS) ReadRegular(name string, limit int64) ([]byte, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	e, ok := m.entries[name]
	switch {
	case !ok:
		return nil, notExist("open", name)
	case e.kind != kindFile:
		return nil, fmt.Errorf("%s is not a regular file: %w", name, fs.ErrInvalid)
	case int64(len(e.data)) > limit:
		return nil, fmt.Errorf("%s is too large: %w", name, fs.ErrInvalid)
	}
	return append([]byte(nil), e.data...), nil
}

// ReadDir lists entry names.
func (m *MemFS) ReadDir(dir string) ([]string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if e, ok := m.entries[dir]; !ok || e.kind != kindDir {
		return nil, notExist("list", dir)
	}
	return m.names(dir), nil
}

// CheckDir accepts a private directory and rejects Unsafe ones.
func (m *MemFS) CheckDir(dir string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	e, ok := m.entries[dir]
	switch {
	case !ok:
		return notExist("inspect", dir)
	case e.kind != kindDir || m.Unsafe[dir] || e.perm&0o022 != 0:
		return fmt.Errorf("%s is not a private directory: %w", dir, fs.ErrInvalid)
	}
	return nil
}

// MakeDir creates dir with perm unless it exists, then checks it.
func (m *MemFS) MakeDir(dir string, perm fs.FileMode) error {
	m.mu.Lock()
	if _, ok := m.entries[dir]; !ok {
		m.mkdirs(dir, perm)
	}
	m.mu.Unlock()
	return m.CheckDir(dir)
}

// CreateExcl creates a file and fails on anything already at name.
func (m *MemFS) CreateExcl(name string, data []byte, perm fs.FileMode) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.entries[name]; ok {
		return fmt.Errorf("create %s: %w", name, fs.ErrExist)
	}
	if d, ok := m.entries[path.Dir(name)]; !ok || d.kind != kindDir {
		return notExist("create", name)
	}
	m.entries[name] = &entry{kind: kindFile, data: append([]byte(nil), data...), perm: perm}
	return nil
}

// WriteAtomic replaces name, a symlink included.
func (m *MemFS) WriteAtomic(name string, data []byte, perm fs.FileMode) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if d, ok := m.entries[path.Dir(name)]; !ok || d.kind != kindDir {
		return notExist("write", name)
	}
	m.entries[name] = &entry{kind: kindFile, data: append([]byte(nil), data...), perm: perm}
	return nil
}

// Remove deletes a file or symlink.
func (m *MemFS) Remove(name string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.entries[name]; !ok {
		return notExist("remove", name)
	}
	delete(m.entries, name)
	return nil
}

// Lock takes a named in-process lock.
func (m *MemFS) Lock(name string) (func(), error) {
	m.mu.Lock()
	l, ok := m.locks[name]
	if !ok {
		l = &sync.Mutex{}
		m.locks[name] = l
	}
	m.mu.Unlock()
	l.Lock()
	return l.Unlock, nil
}
