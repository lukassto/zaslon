//go:build unix

package osfs

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

// parentDefect looks at every directory above the file, from the root down, and
// says why the file cannot be trusted because of one of them, or "" when all
// are sound. A directory is sound when it is a real directory (not a link),
// belongs to the user the guard runs as or to root, and cannot be changed by
// its group or by others (a directory with the sticky bit keeps others from
// replacing entries they do not own, so it counts as sound).
//
// The owner and the mode cannot tell the agent from the person, because both
// run as the same user: this check keeps other users and links out, and the
// guard rules keep the agent's own writes away from the directories. A name
// that is swapped between this look and the open is not caught, which only a
// process that could write the directory could do.
func parentDefect(name string, euid int) string {
	dir := filepath.Dir(filepath.Clean(name))
	cur := string(filepath.Separator)
	steps := strings.Split(strings.Trim(dir, string(filepath.Separator)), string(filepath.Separator))
	for i := -1; i < len(steps); i++ {
		if i >= 0 {
			if steps[i] == "" {
				continue
			}
			cur = filepath.Join(cur, steps[i])
		}
		if d := dirDefect(cur, euid); d != "" {
			return d
		}
	}
	return ""
}

// dirDefect judges one directory on the way to a fact file.
func dirDefect(dir string, euid int) string {
	fi, err := os.Lstat(dir)
	if err != nil {
		return fmt.Sprintf("the directory %s cannot be examined", dir)
	}
	switch {
	case fi.Mode()&fs.ModeSymlink != 0:
		return fmt.Sprintf("the directory %s is a link", dir)
	case !fi.IsDir():
		return fmt.Sprintf("%s is not a directory", dir)
	}
	if st, ok := fi.Sys().(*syscall.Stat_t); ok {
		if owner := int(st.Uid); owner != euid && owner != 0 {
			return fmt.Sprintf("the directory %s is owned by another user", dir)
		}
	} else {
		return fmt.Sprintf("the owner of the directory %s is unknown", dir)
	}
	if fi.Mode().Perm()&0o022 != 0 && fi.Mode()&fs.ModeSticky == 0 {
		return fmt.Sprintf("the directory %s is writable by its group or by others", dir)
	}
	return ""
}
