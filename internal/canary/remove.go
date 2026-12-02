package canary

import (
	"errors"
	"io/fs"
)

// Remove deletes the registration of a canary and, only if the file still has
// the content that was planted, the decoy file. A changed or replaced file is
// left alone: it may now hold something that matters to the person. The
// ignore entry added at planting is removed again.
func (s *Store) Remove(id string) (Removal, error) {
	if !s.cfg.validID(id) {
		return Removal{}, newErr(IDRecordID, nil, id)
	}
	unlock, err := s.lock()
	if err != nil {
		return Removal{}, err
	}
	defer unlock()
	rec, err := s.readRecord(id)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return Removal{}, newErr(IDRecordMissing, err, id)
		}
		return Removal{}, err
	}
	outcome, err := s.removeDecoy(rec)
	if err != nil {
		return Removal{}, err
	}
	if rec.Ignored && outcome != FileChanged {
		if err := s.removeIgnore(rec); err != nil {
			return Removal{}, err
		}
	}
	if err := s.deps.FS.Remove(s.recordPath(id)); err != nil {
		return Removal{}, newErr(IDRemoveRecord, err, rec.Hash)
	}
	return Removal{Canary: rec.canary(), File: outcome}, nil
}

// removeDecoy deletes the decoy if, and only if, it is unchanged.
func (s *Store) removeDecoy(rec record) (FileOutcome, error) {
	data, err := s.deps.FS.ReadRegular(rec.Path, s.cfg.Limits.MaxFileBytes)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return FileMissing, nil
	case err != nil || fileSum(data) != rec.FileSum:
		return FileChanged, nil
	}
	if err := s.deps.FS.Remove(rec.Path); err != nil {
		return "", newErr(IDRemoveFile, err, rec.Path)
	}
	return FileRemoved, nil
}
