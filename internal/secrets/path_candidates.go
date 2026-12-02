package secrets

import (
	"path/filepath"
	"strings"
)

// pathReading is one normalised reading of the input path.
type pathReading struct {
	root rootKind
	segs []string
	glob bool
}

// candidates produces the lexical reading of p and, when the path exists, the
// symlink-resolved one.
func (m *pathMatcher) candidates(p, home string) []pathReading {
	expanded := m.expandVars(strings.ReplaceAll(p, `\`, "/"), home)
	out := []pathReading{m.normalise(expanded.path, home, expanded.unknownRoot)}
	if hasGlob(expanded.path) || expanded.unknownRoot {
		return out
	}
	// Symlinks: try the path as given and, for a relative path, below the
	// working directory. The resolved targets become further candidates.
	target := filepath.FromSlash(expanded.path)
	if !filepath.IsAbs(target) {
		wd, err := m.fsys.Getwd()
		if err != nil {
			return out
		}
		target = filepath.Join(wd, target)
	}
	if resolved, ok := m.resolveExisting(target); ok && resolved != target {
		out = append(out, m.normalise(filepath.ToSlash(resolved), m.resolveHome(home), false))
	}
	return out
}

// resolveExisting resolves the symlinks of p. When p itself does not exist (a
// file about to be created) its parent directory is resolved instead and the
// name re-attached, which still exposes a directory symlink pointing into a
// credential store. Resolving further up would cost one walk per prefix for
// little gain. It reports false when nothing could be resolved.
func (m *pathMatcher) resolveExisting(p string) (string, bool) {
	if r, err := m.fsys.EvalSymlinks(p); err == nil {
		return r, true
	}
	if r, err := m.fsys.EvalSymlinks(filepath.Dir(p)); err == nil {
		return filepath.Join(r, filepath.Base(p)), true
	}
	return "", false
}

func (m *pathMatcher) resolveHome(home string) string {
	if home == "" {
		return ""
	}
	if r, err := m.fsys.EvalSymlinks(home); err == nil {
		return r
	}
	return home
}

func hasGlob(p string) bool { return strings.ContainsAny(p, "*?[") }
