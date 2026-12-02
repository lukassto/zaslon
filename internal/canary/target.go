package canary

import (
	"path/filepath"
)

// target is a validated place for a decoy.
type target struct {
	kind string
	dir  string
	name string
	path string
}

// resolveTarget validates a spec and fixes the final path. The directory is
// resolved through symlinks so the registered path is the one a read of the
// decoy resolves to, and the file name must be a plain name, so nothing can
// climb out of the chosen directory.
func (s *Store) resolveTarget(spec Spec) (target, error) {
	kind, ok := s.formats.Kinds[spec.Kind]
	if !ok {
		return target{}, newErr(IDKindUnknown, nil, spec.Kind)
	}
	name := spec.Name
	if name == "" {
		name = kind.FileName
	}
	if !validName(name) {
		return target{}, newErr(IDSpecName, nil, name)
	}
	if !filepath.IsAbs(spec.Dir) {
		return target{}, newErr(IDSpecDir, nil, spec.Dir)
	}
	dir, err := s.deps.FS.EvalSymlinks(filepath.Clean(spec.Dir))
	if err != nil {
		return target{}, newErr(IDSpecDirResolve, err, spec.Dir)
	}
	if same := samePath(dir, s.dir, s.cfg.Paths.FoldCase); same {
		return target{}, newErr(IDSpecDirState, nil, spec.Dir)
	}
	return target{kind: spec.Kind, dir: dir, name: name, path: filepath.Join(dir, name)}, nil
}
