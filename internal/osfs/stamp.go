package osfs

import (
	"fmt"
	"os"
	"strconv"
)

// StatToken reports the size of a file and a token that changes whenever the file
// is rewritten: size, modification time, inode and, where the system has it,
// the change time. The change time matters because a process can set a
// modification time back but cannot set the change time, so a file replaced
// with equal size and a restored mtime still gets another token. Callers
// compare the token for equality and read nothing else from it. A missing
// file is an error that satisfies [os.IsNotExist] and errors.Is(fs.ErrNotExist).
func (FS) StatToken(name string) (size int64, token string, err error) {
	info, err := os.Stat(name)
	if err != nil {
		return 0, "", fmt.Errorf("stat %s: %w", name, err)
	}
	extra := statExtra(info)
	return info.Size(), strconv.FormatInt(info.Size(), 10) + ":" + strconv.FormatInt(info.ModTime().UnixNano(), 10) + ":" + extra, nil
}
