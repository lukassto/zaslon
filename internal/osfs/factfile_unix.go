//go:build unix

package osfs

import (
	"fmt"
	"io"
	"os"
	"syscall"
)

// ReadFactFile opens a file without following a link, looks at the open file
// and reads at most limit+1 bytes from it. The information belongs to the file
// that was read, so a name that is swapped afterwards cannot change it. It also
// reports the first directory above the file that cannot be trusted, see
// [parentDefect]: the open refuses a link only in the last name of the path.
func ReadFactFile(name string, limit int64) ([]byte, FactFileInfo, error) {
	f, err := os.OpenFile(name, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0) //nolint:gosec // G304: the path is a fact file the user declared
	if err != nil {
		return nil, FactFileInfo{}, fmt.Errorf("open fact file: %w", err)
	}
	defer func() { _ = f.Close() }()
	fi, err := f.Stat()
	if err != nil {
		return nil, FactFileInfo{}, fmt.Errorf("stat fact file: %w", err)
	}
	info := FactFileInfo{
		Regular: fi.Mode().IsRegular(), Size: fi.Size(), Perm: uint32(fi.Mode().Perm()), Owner: -1,
		ParentDefect: parentDefect(name, os.Geteuid()),
	}
	if st, ok := fi.Sys().(*syscall.Stat_t); ok {
		info.Owner = int(st.Uid)
	}
	if !info.Regular || info.Size > limit {
		return nil, info, nil
	}
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		return nil, info, fmt.Errorf("read fact file: %w", err)
	}
	return data, info, nil
}
