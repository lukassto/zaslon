package taint

import (
	"io/fs"
	"time"
)

// Clock tells the time.
type Clock interface {
	Now() time.Time
}

// FS is the part of the file system the store uses.
type FS interface {
	Lstat(name string) (fs.FileInfo, error)
	MkdirAll(dir string, perm fs.FileMode) error
	// ReadLimited returns at most limit+1 bytes of the file.
	ReadLimited(name string, limit int64) ([]byte, error)
	// ReplaceFile stores data as name atomically through a temporary file in dir.
	ReplaceFile(dir, tmpPrefix, name string, data []byte) error
	Remove(name string) error
	ReadDir(name string) ([]fs.DirEntry, error)
	Touch(name string, at time.Time) error
}

// Locker takes an exclusive lock on a file. Waiting too long is an error that
// satisfies errors.Is(err, system.ErrTimeout).
type Locker interface {
	Lock(path string) (unlock func(), err error)
}

// Trust says why a directory must not hold state, or "" when it may.
type Trust interface {
	Reason(fi fs.FileInfo) string
}

// Deps are the outside world of a [Store].
type Deps struct {
	Clock  Clock
	FS     FS
	Locker Locker
	Trust  Trust
}
