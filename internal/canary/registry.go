package canary

import (
	"errors"
	"io/fs"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// loaded is what a scan of the state directory found.
type loaded struct {
	recs []record
	bad  []string
}

// loadAll reads every record. A damaged record is listed in bad and skipped. An
// error is returned only when the directory itself cannot be trusted or read.
func (s *Store) loadAll() (loaded, error) {
	err := s.deps.FS.CheckDir(s.dir)
	if errors.Is(err, fs.ErrNotExist) {
		return loaded{}, nil
	}
	if err != nil {
		return loaded{}, newErr(IDRegistryDir, err, s.dir)
	}
	names, err := s.deps.FS.ReadDir(s.dir)
	if err != nil {
		return loaded{}, newErr(IDRegistryRead, err, s.dir)
	}
	slices.Sort(names)
	var l loaded
	for _, name := range names {
		if !strings.HasSuffix(name, s.cfg.State.RecordSuffix) {
			continue
		}
		s.loadOne(&l, name)
	}
	slices.SortFunc(l.recs, compareRecords)
	return l, nil
}

func (s *Store) loadOne(l *loaded, name string) {
	if len(l.recs)+len(l.bad) >= s.cfg.Limits.MaxCanaries {
		l.bad = append(l.bad, name)
		return
	}
	id := strings.TrimSuffix(name, s.cfg.State.RecordSuffix)
	r, err := s.readRecord(id)
	if err != nil {
		l.bad = append(l.bad, name)
		return
	}
	l.recs = append(l.recs, r)
}

// readRecord loads the record of id and checks that the file name and the
// content agree, so a record cannot be copied under another id.
func (s *Store) readRecord(id string) (record, error) {
	if !s.cfg.validID(id) {
		return record{}, newErr(IDRecordID, nil, id)
	}
	data, err := s.deps.FS.ReadRegular(s.recordPath(id), s.cfg.Limits.MaxRecordBytes)
	if err != nil {
		return record{}, newErr(IDRegistryRead, err, s.dir)
	}
	r, err := decodeRecord(data, s.cfg)
	if err != nil {
		return record{}, newErr(IDRecordBad, err, id, "content")
	}
	if r.ID != id {
		return record{}, newErr(IDRecordBad, nil, id, "id differs from file name")
	}
	return r, nil
}

func compareRecords(a, b record) int {
	if c := a.CreatedAt.Compare(b.CreatedAt); c != 0 {
		return c
	}
	return strings.Compare(a.ID, b.ID)
}

func (s *Store) writeRecord(r record) error {
	data, err := encodeRecord(r)
	if err != nil {
		return err
	}
	return s.deps.FS.WriteAtomic(s.recordPath(r.ID), data, s.cfg.Plant.FileMode.Perm())
}

func (l loaded) corruptError() error {
	if len(l.bad) == 0 {
		return nil
	}
	quoted := make([]string, len(l.bad))
	for i, name := range l.bad {
		quoted[i] = strconv.Quote(name)
	}
	return newErr(IDRegistryCorrupt, nil, len(l.bad), strings.Join(quoted, ", "))
}

// find returns the record registered for path.
func (l loaded) find(path string, fold bool) (record, bool) {
	for _, r := range l.recs {
		if samePath(r.Path, path, fold) {
			return r, true
		}
	}
	return record{}, false
}

func samePath(a, b string, fold bool) bool {
	a, b = filepath.Clean(a), filepath.Clean(b)
	if fold {
		return strings.EqualFold(a, b)
	}
	return a == b
}
