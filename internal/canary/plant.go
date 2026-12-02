package canary

import (
	"errors"
	"io/fs"
)

// Plant writes a decoy file and registers it. It refuses to overwrite anything,
// including a symlink, and writes the file with the private file mode. The
// returned Canary holds no secret.
func (s *Store) Plant(spec Spec) (Canary, error) {
	t, err := s.resolveTarget(spec)
	if err != nil {
		return Canary{}, err
	}
	unlock, err := s.lock()
	if err != nil {
		return Canary{}, err
	}
	defer unlock()
	if err := s.checkRoom(t); err != nil {
		return Canary{}, err
	}
	mat, err := s.gen.Generate(t.kind)
	if err != nil {
		return Canary{}, err
	}
	rec, err := s.newRecord(t, mat)
	if err != nil {
		return Canary{}, err
	}
	if err := s.install(&rec, t, mat); err != nil {
		return Canary{}, err
	}
	return rec.canary(), nil
}

// checkRoom enforces the canary limit and one canary per path.
func (s *Store) checkRoom(t target) error {
	l, err := s.loadAll()
	if err != nil {
		return err
	}
	if r, dup := l.find(t.path, s.cfg.Paths.FoldCase); dup {
		return newErr(IDPlantRegistered, nil, t.path, r.ID)
	}
	if len(l.recs)+len(l.bad) >= s.cfg.Limits.MaxCanaries {
		return newErr(IDPlantLimit, nil, s.cfg.Limits.MaxCanaries)
	}
	return nil
}

func (s *Store) newRecord(t target, mat Material) (record, error) {
	id, err := s.gen.newID()
	if err != nil {
		return record{}, err
	}
	return record{
		Version:   recordVersion,
		ID:        id,
		Kind:      t.kind,
		Path:      t.path,
		Hash:      refHash(mat.Anchors, s.cfg.Hash.Length),
		CreatedAt: s.deps.Now().UTC(),
		FileSum:   fileSum(mat.Content),
		Anchors:   mat.Anchors,
	}, nil
}

// install writes the ignore entry, the decoy and the record. If the record
// cannot be written, the decoy is removed again so no unregistered decoy stays.
func (s *Store) install(rec *record, t target, mat Material) error {
	added, err := s.addIgnore(t)
	if err != nil {
		return err
	}
	rec.Ignored = added
	err = s.deps.FS.CreateExcl(t.path, mat.Content, s.cfg.Plant.FileMode.Perm())
	if errors.Is(err, fs.ErrExist) {
		return newErr(IDPlantExists, err, t.path)
	}
	if err != nil {
		return newErr(IDPlantWrite, err, t.path)
	}
	if err := s.writeRecord(*rec); err != nil {
		_ = s.deps.FS.Remove(t.path)
		return newErr(IDRecordWrite, err, rec.ID)
	}
	return nil
}
