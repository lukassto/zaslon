package audit

import (
	"io"
	"os"
)

// Append adds one entry to the chain. A failure to log is returned and never
// swallowed here: the hook decides whether it is fatal and reports it in doctor.
func (l *Log) Append(e Entry) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	big, err := l.appendEntry(e)
	if err != nil || !big {
		return err
	}
	// The entry is written. A log that grew beyond its cap moves aside, so the
	// size of the live file stays bounded however many entries the hook writes.
	return l.RotateDefault()
}

// appendEntry writes one entry and reports whether the log is now larger than
// the rotation cap. The caller holds l.mu.
func (l *Log) appendEntry(e Entry) (bool, error) {
	e, err := l.normalize(e)
	if err != nil {
		return false, err
	}
	e.Time = l.deps.Clock.Now().UTC().Format(l.cfg.TimeLayout)

	unlock, err := l.lock()
	if err != nil {
		return false, err
	}
	defer unlock()
	f, err := l.deps.FS.OpenLog(l.path, l.cfg.Files.FileMode)
	if err != nil {
		return false, err
	}
	defer func() { _ = f.Close() }()

	prev, err := l.headCached(f)
	if err != nil {
		return false, err
	}
	line, e, err := seal(e, prev)
	if err != nil {
		return false, err
	}
	if n, err := f.Write(line); err != nil || n != len(line) {
		if err == nil {
			err = io.ErrShortWrite
		}
		return false, wrap("write_entry", err)
	}
	l.lastHash = e.Hash
	l.lastInfo, _ = f.Stat()
	return l.lastInfo != nil && l.lastInfo.Size() > l.cfg.Rotation.MaxBytes, nil
}

// headCached returns the hash to chain to. The cache is only a shortcut for a
// process that appends many entries: it is used when the file is the same one
// and has the size this Log left behind, otherwise the tail is read again.
func (l *Log) headCached(f File) (string, error) {
	if l.lastHash != "" && l.lastInfo != nil {
		if fi, err := f.Stat(); err == nil && os.SameFile(fi, l.lastInfo) && fi.Size() == l.lastInfo.Size() {
			return l.lastHash, nil
		}
	}
	return l.readHead(f, true)
}
