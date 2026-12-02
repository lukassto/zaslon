package blast

import (
	"errors"
	"fmt"
	"io/fs"
	"time"
)

// OverwriteResult describes the file a write would replace. Only metadata is
// read, never the content.
type OverwriteResult struct {
	Exists bool
	Size   int64
	// Age is how long ago the file was modified, never negative.
	Age time.Duration
}

// Overwrite stats target. A missing file is a result with Exists false, any
// other failure is an error.
func (m Measurer) Overwrite(target string) (OverwriteResult, error) {
	info, err := m.FS.Lstat(target)
	if errors.Is(err, fs.ErrNotExist) {
		return OverwriteResult{}, nil
	}
	if err != nil {
		return OverwriteResult{}, fmt.Errorf("blast: %w", err)
	}
	age := max(m.Now().Sub(info.ModTime()), 0)
	return OverwriteResult{Exists: true, Size: info.Size(), Age: age}, nil
}
