package canary

import (
	"errors"
	"path/filepath"
)

// Store is a directory of canary records. It is safe for concurrent use by
// goroutines and processes: writers take the lock, readers rely on atomic
// writes.
type Store struct {
	dir     string
	cfg     Config
	formats Formats
	deps    Deps
	gen     *Generator
}

// NewStore binds a store to dir. Nothing touches the disk until a method runs.
func NewStore(dir string, deps Deps, cfg Config, formats Formats) (*Store, error) {
	if deps.FS == nil || deps.Now == nil || deps.Rand == nil {
		return nil, errors.New("canary: store needs a file system, a clock and a random source")
	}
	if !filepath.IsAbs(dir) {
		return nil, newErr(IDRegistryDir, nil, dir)
	}
	return &Store{
		dir:     filepath.Clean(dir),
		cfg:     cfg,
		formats: formats,
		deps:    deps,
		gen:     NewGenerator(formats, cfg, deps.Rand),
	}, nil
}

// Kinds lists the canary kinds that can be planted.
func (s *Store) Kinds() []string { return s.formats.KindNames() }

// Catalogue returns the message catalogue, for rendering hits.
func (s *Store) Catalogue() (Catalogue, error) { return LoadCatalogue() }

func (s *Store) recordPath(id string) string {
	return filepath.Join(s.dir, id+s.cfg.State.RecordSuffix)
}

func (s *Store) lockPath() string { return filepath.Join(s.dir, s.cfg.State.LockName) }

// lock prepares the directory and takes the exclusive lock.
func (s *Store) lock() (func(), error) {
	if err := s.deps.FS.MakeDir(s.dir, s.cfg.Plant.DirMode.Perm()); err != nil {
		return nil, newErr(IDRegistryDir, err, s.dir)
	}
	unlock, err := s.deps.FS.Lock(s.lockPath())
	if err != nil {
		return nil, newErr(IDRegistryLock, err)
	}
	return unlock, nil
}
