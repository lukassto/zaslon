package config

import (
	"io/fs"
)

// memFS is an in-memory FS.
type memFS struct {
	files map[string][]byte
	err   error
}

func newMem(files map[string]string) *memFS {
	m := &memFS{files: map[string][]byte{}}
	for k, v := range files {
		m.files[k] = []byte(v)
	}
	return m
}

func (m *memFS) ReadFile(name string) ([]byte, error) {
	if m.err != nil {
		return nil, m.err
	}
	d, ok := m.files[name]
	if !ok {
		return nil, fs.ErrNotExist
	}
	return d, nil
}

func (m *memFS) WriteFile(name string, data []byte, _ fs.FileMode) error {
	m.files[name] = data
	return nil
}

func env(kv map[string]string) func(string) string {
	return func(k string) string { return kv[k] }
}
