//go:build unix

package osfs

import (
	"io/fs"
	"strconv"
	"syscall"
)

// statExtra is the inode and the change time.
func statExtra(info fs.FileInfo) string {
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return "-"
	}
	return strconv.FormatUint(uint64(st.Ino), 10) + ":" + strconv.FormatInt(changeNano(st), 10) //nolint:unconvert // Ino is 32 bit on some systems
}
