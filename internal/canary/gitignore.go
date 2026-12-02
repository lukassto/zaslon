package canary

import (
	"errors"
	"io/fs"
	"path/filepath"
	"strings"
)

// ignoreLine is the .gitignore entry for a decoy: anchored to the directory of
// the ignore file, so it cannot hide a file of the same name elsewhere.
func ignoreLine(name string) string { return "/" + name }

// addIgnore appends the decoy to the .gitignore next to it, unless an entry
// exists. It reports whether it added a line, which is what Remove may undo.
func (s *Store) addIgnore(t target) (bool, error) {
	if !s.cfg.Plant.GitIgnore {
		return false, nil
	}
	path := filepath.Join(t.dir, s.cfg.Plant.IgnoreFile)
	old, err := s.deps.FS.ReadRegular(path, s.cfg.Limits.MaxFileBytes)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return false, newErr(IDPlantIgnore, err, path)
	}
	line := ignoreLine(t.name)
	if hasLine(string(old), line) {
		return false, nil
	}
	text := string(old)
	if text != "" && !strings.HasSuffix(text, "\n") {
		text += "\n"
	}
	if err := s.deps.FS.WriteAtomic(path, []byte(text+line+"\n"), s.cfg.Plant.IgnoreMode.Perm()); err != nil {
		return false, newErr(IDPlantIgnore, err, path)
	}
	return true, nil
}

// removeIgnore deletes the line addIgnore added. Other content stays.
func (s *Store) removeIgnore(r record) error {
	dir, name := filepath.Split(r.Path)
	path := filepath.Join(dir, s.cfg.Plant.IgnoreFile)
	old, err := s.deps.FS.ReadRegular(path, s.cfg.Limits.MaxFileBytes)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return newErr(IDRemoveIgnore, err, path)
	}
	text, removed := dropLine(string(old), ignoreLine(name))
	if !removed {
		return nil
	}
	if err := s.deps.FS.WriteAtomic(path, []byte(text), s.cfg.Plant.IgnoreMode.Perm()); err != nil {
		return newErr(IDRemoveIgnore, err, path)
	}
	return nil
}

func hasLine(text, line string) bool {
	_, found := dropLine(text, line)
	return found
}

// dropLine removes every line equal to line and reports whether one was there.
func dropLine(text, line string) (string, bool) {
	lines := strings.SplitAfter(text, "\n")
	out := lines[:0:0]
	found := false
	for _, l := range lines {
		if strings.TrimRight(l, "\r\n") == line {
			found = true
			continue
		}
		out = append(out, l)
	}
	return strings.Join(out, ""), found
}
