package audit

import (
	"io"
	"io/fs"
	"time"
)

// Clock tells the time.
type Clock interface {
	Now() time.Time
}

// File is an open log file.
type File interface {
	io.ReaderAt
	io.Writer
	io.Closer
	Stat() (fs.FileInfo, error)
	Truncate(size int64) error
}

// FS is the part of the file system the log uses.
type FS interface {
	Lstat(name string) (fs.FileInfo, error)
	MkdirAll(dir string, perm fs.FileMode) error
	// Open opens a file for reading.
	Open(name string) (io.ReadCloser, error)
	// OpenLog opens or creates the log for reading its tail and appending. It refuses links and non regular files.
	OpenLog(name string, perm fs.FileMode) (File, error)
	// CreateExclusive writes a file that must not exist yet.
	CreateExclusive(name string, data []byte, perm fs.FileMode) error
	Link(oldname, newname string) error
	Rename(oldname, newname string) error
	Remove(name string) error
	// Exists reports whether err means that the file already exists.
	Exists(err error) bool
}

// Locker takes an exclusive lock on a file. Waiting too long is an error that
// satisfies errors.Is(err, system.ErrTimeout).
type Locker interface {
	Lock(path string) (unlock func(), err error)
}

// Deps are the outside world of a [Log].
type Deps struct {
	Clock  Clock
	FS     FS
	Locker Locker
}
