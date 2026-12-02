package system

import "errors"

// Sentinels. Their text is an identifier, not a message: callers map them to
// their own catalogue entry.
var (
	// ErrTimeout means a lock could not be taken within its wait time.
	ErrTimeout = errors.New("lock-timeout")
	// ErrSymlink means a path that must be a plain file or directory is a symlink.
	ErrSymlink = errors.New("symlink")
	// ErrNotRegular means a log path is not a regular file.
	ErrNotRegular = errors.New("not-regular")
)
