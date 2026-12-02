//go:build darwin || dragonfly || freebsd || linux || netbsd || openbsd

package system

import (
	"io/fs"
	"os"
	"syscall"
)

// Reasons returned by [Trust.Reason].
const (
	ReasonWorldWritable = "world-writable"
	ReasonOtherUser     = "other-user"
)

// worldWrite is the "others may write" permission bit.
const worldWrite = 0o002

// Trust judges whether a directory may hold state.
type Trust struct{}

// Reason returns "" when fi is acceptable and otherwise why not. A directory
// that anyone can write to, or that belongs to someone else, could have been
// prepared by an attacker.
func (Trust) Reason(fi fs.FileInfo) string {
	if fi.Mode().Perm()&worldWrite != 0 {
		return ReasonWorldWritable
	}
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !ok || int(st.Uid) != os.Geteuid() {
		return ReasonOtherUser
	}
	return ""
}
