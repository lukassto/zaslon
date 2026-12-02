//go:build !(darwin || dragonfly || freebsd || linux || netbsd || openbsd)

package system

import "io/fs"

// Reasons returned by [Trust.Reason].
const (
	ReasonWorldWritable = "world-writable"
	ReasonOtherUser     = "other-user"
)

// Trust judges whether a directory may hold state.
type Trust struct{}

// Reason accepts every directory: permission bits and ownership have no
// portable meaning here.
func (Trust) Reason(fs.FileInfo) string { return "" }
