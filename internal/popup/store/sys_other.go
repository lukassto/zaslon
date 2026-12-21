//go:build !(darwin || dragonfly || freebsd || linux || netbsd || openbsd)

package store

import (
	"errors"
	"os"
	"time"
)

// errUnsupported is returned where the popup's state store cannot be trusted.
// The popup is a macOS feature; elsewhere every store call fails, so the hook
// gives no answer and the host asks as usual.
var errUnsupported = errors.New("the popup state store is not supported on this platform")

// OwnedByUser cannot check the owner here, so no file counts as safe.
func OwnedByUser(os.FileInfo) bool { return false }

// lockExclusive always fails here, which keeps every write fail closed.
func lockExclusive(*os.File, time.Duration) error { return errUnsupported }
