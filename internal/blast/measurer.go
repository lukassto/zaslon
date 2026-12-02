package blast

import (
	"context"
	"errors"
	"io/fs"
	"time"
)

// Errors that make the caller drop the line.
var (
	// ErrNotApplicable means the target has no meaningful measurement, such as
	// a directory that a command without a recursive flag cannot act on.
	ErrNotApplicable = errors.New("blast: not applicable")
	// ErrBadRef means a reference name is not safe to hand to git.
	ErrBadRef = errors.New("blast: unsafe reference name")
)

// FS is the file system access of the measurement. It never opens a file.
type FS interface {
	// Lstat describes a file and does not follow a symlink.
	Lstat(name string) (fs.FileInfo, error)
	// ReadDirN lists at most n entries of a directory, in no fixed order.
	ReadDirN(name string, n int) ([]fs.DirEntry, error)
}

// Git runs read-only git commands.
type Git interface {
	// Run runs git with args in dir and returns at most limit bytes of stdout.
	// truncated is true when the output was longer. A failing command is an error.
	Run(ctx context.Context, dir string, args []string, limit int) (out []byte, truncated bool, err error)
}

// Limits bound one measurement.
type Limits struct {
	// MaxEntries caps the directory entries visited by a tree walk and the
	// records counted from git output.
	MaxEntries int
	// MaxDepth caps how deep a tree walk descends.
	MaxDepth int
	// MaxGitBytes caps the output read from git.
	MaxGitBytes int
	// GitCap caps the commit count that rev-list reports.
	GitCap int
}

// Measurer runs the measurements. The zero value does nothing useful: set FS
// and Git. Now is the clock for ages, so tests are deterministic.
type Measurer struct {
	FS     FS
	Git    Git
	Limits Limits
	Now    func() time.Time
}
