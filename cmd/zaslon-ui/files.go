package main

import (
	"io/fs"
	"os"
	"path/filepath"

	"github.com/lukassto/zaslon/internal/osfs"
)

// diskFiles adds directory creation and listing to the atomic writer of osfs.
type diskFiles struct{ osfs.FS }

func (d diskFiles) WriteFile(name string, data []byte, perm fs.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(name), 0o700); err != nil {
		return err //nolint:wrapcheck // the caller names the file
	}
	return d.FS.WriteFile(name, data, perm)
}

func (diskFiles) Remove(name string) error {
	return os.Remove(name) //nolint:wrapcheck // the caller decides what a failed removal means
}

func (diskFiles) List(dir string) ([]string, error) {
	ents, err := os.ReadDir(dir)
	if err != nil {
		return nil, err //nolint:wrapcheck // a missing directory is an empty history for the caller
	}
	out := make([]string, 0, len(ents))
	for _, e := range ents {
		if !e.IsDir() {
			out = append(out, e.Name())
		}
	}
	return out, nil
}
