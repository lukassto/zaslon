package taint

import (
	"encoding/json"
	"errors"
	"io/fs"
	"path/filepath"
	"time"
)

// RecordTrustedUse notes that the patterns just let a fetch pass untainted.
// The dashboard shows it as "last used", so a person can tell a pattern that
// still matters from one that is dead weight. It is a courtesy: no lock (a
// lost update only makes a time a minute old), a pattern that was recorded
// within the configured gap is not written again, and every failure is
// returned for the caller to drop. The record never decides a verdict.
func (s *Store) RecordTrustedUse(now time.Time, patterns []string) error {
	path := filepath.Join(s.dir, s.cfg.Files.TrustedUseName)
	used, err := s.readTrustedUse(path)
	if err != nil {
		// A damaged record is replaced rather than left to block the new one.
		used = map[string]int64{}
	}
	changed := false
	for _, p := range patterns {
		if last, ok := used[p]; ok && now.Sub(time.UnixMilli(last)) < s.cfg.Limits.TrustedUseGap {
			continue
		}
		used[p] = now.UnixMilli()
		changed = true
	}
	if !changed {
		return nil
	}
	data, err := json.Marshal(used)
	if err != nil {
		return wrap("trusted_use", err)
	}
	if int64(len(data)) > s.cfg.Limits.MaxTrustedUse {
		return corrupt("too_large", "limit", itoa(int(s.cfg.Limits.MaxTrustedUse)))
	}
	if err := s.deps.FS.ReplaceFile(s.dir, s.cfg.Files.TmpPrefix, path, data); err != nil {
		return wrap("trusted_use", err)
	}
	return nil
}

// TrustedUse returns when each trusted pattern last let a fetch pass, in
// Unix milliseconds. A missing record is empty, not an error.
func (s *Store) TrustedUse() (map[string]int64, error) {
	return s.readTrustedUse(filepath.Join(s.dir, s.cfg.Files.TrustedUseName))
}

func (s *Store) readTrustedUse(path string) (map[string]int64, error) {
	out := map[string]int64{}
	fi, err := s.deps.FS.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return out, nil
	}
	if err != nil {
		return out, wrap("trusted_use", err)
	}
	if !fi.Mode().IsRegular() {
		return out, corrupt("not_regular")
	}
	data, err := s.deps.FS.ReadLimited(path, s.cfg.Limits.MaxTrustedUse)
	if err != nil {
		return out, wrap("trusted_use", err)
	}
	if int64(len(data)) > s.cfg.Limits.MaxTrustedUse {
		return out, corrupt("too_large", "limit", itoa(int(s.cfg.Limits.MaxTrustedUse)))
	}
	if err := json.Unmarshal(data, &out); err != nil {
		return map[string]int64{}, corrupt("bad_json", "detail", "not valid JSON")
	}
	return out, nil
}
