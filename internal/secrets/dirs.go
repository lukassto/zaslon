package secrets

import (
	"path"
	"path/filepath"
	"slices"
	"strings"
)

// CredentialDirs lists the directories of the home directory that hold
// credential files, derived from the catalogue of paths.yml: the directory of
// each home-anchored pattern up to its first wildcard. A pattern directly in
// the home directory (such as ~/.npmrc) adds nothing, the home directory is
// not a credential directory. Weak-evidence entries are left out. The result
// is sorted and without duplicates, and empty when the catalogue cannot be
// loaded.
func (r *Redactor) CredentialDirs(home string) []string {
	m, err := r.paths.get(r.buildPaths)
	if err != nil || home == "" {
		return nil
	}
	var out []string
	for _, e := range m.p.Entries {
		if e.Low {
			continue
		}
		for _, pat := range e.Patterns {
			if dir, ok := patternDir(pat); ok {
				out = append(out, filepath.Join(home, filepath.FromSlash(dir)))
			}
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// patternDir returns the directory a home-anchored pattern points into.
func patternDir(pat string) (string, bool) {
	rel, ok := strings.CutPrefix(pat, "~/")
	if !ok {
		return "", false
	}
	if i := strings.IndexAny(rel, "*?[{"); i >= 0 {
		rel = rel[:i]
		if !strings.HasSuffix(rel, "/") {
			rel = path.Dir(rel + "x")
		}
	} else {
		rel = path.Dir(rel)
	}
	rel = strings.Trim(rel, "/")
	if rel == "" || rel == "." {
		return "", false
	}
	return rel, true
}
