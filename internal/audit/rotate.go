package audit

import (
	"fmt"
	"path/filepath"
	"time"
)

// Rotate rotates the log at path with the embedded configuration and the real
// file system, see [Log.Rotate].
func Rotate(path string, maxBytes int64) error {
	cfg, err := DefaultConfig()
	if err != nil {
		return err
	}
	return newLog(filepath.Clean(path), cfg, SystemDeps(cfg)).Rotate(maxBytes)
}

// RotateDefault rotates once the log is larger than Config.Rotation.MaxBytes.
func (l *Log) RotateDefault() error { return l.Rotate(l.cfg.Rotation.MaxBytes) }

// Rotate moves the log aside once it is larger than maxBytes and starts a new
// one whose first entry chains to the last hash of the old file, so the chain
// is continuous across files. The old file is kept as "<path>.<UTC timestamp>".
// The switch is one atomic rename of the finished new file over the log path,
// so no process ever sees a missing or unlinked log. Rotate needs hard links,
// which every supported file system offers.
func (l *Log) Rotate(maxBytes int64) error {
	if maxBytes <= 0 {
		return fail("max_size")
	}
	unlock, err := l.lock()
	if err != nil {
		return err
	}
	defer unlock()
	big, err := l.exceeds(maxBytes)
	if err != nil || !big {
		return err
	}
	prev, err := l.headOfLog()
	if err != nil {
		return err
	}
	now := l.deps.Clock.Now().UTC()
	line, err := l.firstOfNext(prev, now)
	if err != nil {
		return err
	}
	return l.switchTo(line, now)
}

// exceeds reports whether the log exists and is larger than maxBytes.
func (l *Log) exceeds(maxBytes int64) (bool, error) {
	fi, err := l.deps.FS.Lstat(l.path)
	if isMissing(err) {
		return false, nil
	}
	if err != nil {
		return false, wrap("stat_log", err)
	}
	return fi.Size() > maxBytes, nil
}

func (l *Log) headOfLog() (string, error) {
	f, err := l.deps.FS.OpenLog(l.path, l.cfg.Files.FileMode)
	if err != nil {
		return "", err
	}
	prev, err := l.readHead(f, true)
	_ = f.Close()
	return prev, err
}

// firstOfNext builds the first line of the new file: the rotate entry.
func (l *Log) firstOfNext(prev string, now time.Time) ([]byte, error) {
	r := l.cfg.Rotation
	e, err := l.normalize(Entry{Event: r.Event, Reason: r.Reason})
	if err != nil {
		return nil, err
	}
	e.Time = now.Format(l.cfg.TimeLayout)
	line, _, err := seal(e, prev)
	return line, err
}

// switchTo writes the new file next to the log, keeps the old one under a
// second name and renames the new one over the log path.
func (l *Log) switchTo(line []byte, now time.Time) error {
	fresh := l.path + l.cfg.Files.NewSuffix
	_ = l.deps.FS.Remove(fresh)
	if err := l.deps.FS.CreateExclusive(fresh, line, l.cfg.Files.FileMode); err != nil {
		return wrap("create_new", err)
	}
	if err := l.linkAside(now.Format(l.cfg.Rotation.StampLayout)); err != nil {
		_ = l.deps.FS.Remove(fresh)
		return err
	}
	return wrap("switch_log", l.deps.FS.Rename(fresh, l.path))
}

// linkAside gives the current log a second name, "<path>.<stamp>", trying a
// numbered variant if rotations collide within one second.
func (l *Log) linkAside(stamp string) error {
	for i := range l.cfg.Rotation.MaxCollisions {
		name := l.path + "." + stamp
		if i > 0 {
			name = fmt.Sprintf("%s-%d", name, i)
		}
		err := l.deps.FS.Link(l.path, name)
		if err == nil {
			return nil
		}
		if !l.deps.FS.Exists(err) {
			return wrap("keep_rotated", err)
		}
	}
	return fail("too_many_rotations")
}
