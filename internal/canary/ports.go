package canary

import (
	"io"
	"io/fs"
	"time"
)

// PathResolver resolves symlinks in a path, like filepath.EvalSymlinks.
type PathResolver interface {
	EvalSymlinks(name string) (string, error)
}

// FileReader is the read side of the file system the package needs.
type FileReader interface {
	PathResolver
	// ReadRegular reads a regular file of at most limit bytes without following
	// a symlink at name. Anything else fails with an error that wraps
	// [fs.ErrInvalid], a missing file with one that wraps [fs.ErrNotExist].
	ReadRegular(name string, limit int64) ([]byte, error)
	// ReadDir lists the entry names of dir.
	ReadDir(dir string) ([]string, error)
	// CheckDir fails unless dir is a private directory of the current user. A
	// missing directory wraps [fs.ErrNotExist].
	CheckDir(dir string) error
}

// FileWriter is the write side of the file system the package needs.
type FileWriter interface {
	// MakeDir creates dir and its parents with the private directory mode and
	// then applies the same checks as [FileReader.CheckDir].
	MakeDir(dir string, perm fs.FileMode) error
	// CreateExcl creates name with perm and writes data. It fails with an
	// error wrapping [fs.ErrExist] if anything, including a symlink, is at name.
	CreateExcl(name string, data []byte, perm fs.FileMode) error
	// WriteAtomic replaces name through a temporary file in the same directory.
	WriteAtomic(name string, data []byte, perm fs.FileMode) error
	// Remove deletes name. A symlink is removed, never followed.
	Remove(name string) error
}

// Locker takes an exclusive lock that other processes and goroutines respect.
type Locker interface {
	Lock(name string) (unlock func(), err error)
}

// FS is everything the store needs from the file system.
type FS interface {
	FileReader
	FileWriter
	Locker
}

// Deps are the outside world, injected by the composition root.
type Deps struct {
	FS FS
	// Now is the clock, normally time.Now.
	Now func() time.Time
	// Rand is the random source, normally crypto/rand.Reader.
	Rand io.Reader
}
