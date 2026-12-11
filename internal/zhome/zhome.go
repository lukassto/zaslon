// Package zhome validates ZASLON_HOME, the one directory that holds the
// config, state, audit log and policy defaults of an isolated Zaslon.
//
// The directory decides which rules the guard obeys, so it is held to the
// standard of a guard file: an absolute path, a real directory (not a link)
// that the running user owns and that nobody else can write. Everything else
// is an error, and the callers fail closed on it.
package zhome

import (
	"errors"
	"io/fs"
	"path/filepath"
	"strings"
)

// EnvName is the environment variable that names the directory.
const EnvName = "ZASLON_HOME"

// StateFolder is the folder below the directory that holds the state: trust
// pins, audit log, taint and approvals.
const StateFolder = "state"

// Codes of [Error].
const (
	CodeRelative = "relative"
	CodeDotDot   = "dotdot"
	CodeMissing  = "missing"
	CodeNotDir   = "not_dir"
	CodeLink     = "link"
	CodeOwner    = "owner"
	CodeWritable = "writable"
	CodeUnknown  = "unknown"
	CodeStat     = "stat"
)

// Error says why a value is not usable. The code selects the catalogue text.
type Error struct {
	Code  string
	Value string
}

func (e *Error) Error() string { return EnvName + " " + e.Code + ": " + e.Value }

// Info is what the check needs to know about a path.
type Info struct {
	Dir     bool
	Symlink bool
	Perm    fs.FileMode
	// Owner is the numeric user id of the owner, -1 when the platform has none.
	Owner int
}

// FS is the file system access of [Resolve]. Real code passes [OS].
type FS interface {
	// Lstat describes the path itself, without following a link.
	Lstat(path string) (Info, error)
	// EvalSymlinks resolves the links in the directories above the path.
	EvalSymlinks(path string) (string, error)
}

// Resolve reads ZASLON_HOME. It returns "" without an error when the variable
// is unset or empty. A set value that does not pass the checks is an error,
// never a silent fall back to the default locations: the person asked for an
// isolated guard, and a default one would read other rules. euid is the user
// id of the process.
func Resolve(getenv func(string) string, fsys FS, euid int) (string, error) {
	v := getenv(EnvName)
	if v == "" {
		return "", nil
	}
	return Validate(v, fsys, euid)
}

// Validate checks one value and returns the cleaned path with the links of the
// directories above it resolved.
func Validate(v string, fsys FS, euid int) (string, error) {
	if !filepath.IsAbs(v) {
		return "", &Error{CodeRelative, v}
	}
	for _, seg := range strings.FieldsFunc(v, func(r rune) bool { return r == '/' || r == filepath.Separator }) {
		if seg == ".." {
			return "", &Error{CodeDotDot, v}
		}
	}
	p := filepath.Clean(v)
	info, err := fsys.Lstat(p)
	if errors.Is(err, fs.ErrNotExist) {
		return "", &Error{CodeMissing, p}
	}
	if err != nil {
		return "", &Error{CodeStat, p}
	}
	switch {
	case info.Symlink:
		return "", &Error{CodeLink, p}
	case !info.Dir:
		return "", &Error{CodeNotDir, p}
	case info.Owner < 0 || euid < 0:
		return "", &Error{CodeUnknown, p}
	case info.Owner != euid:
		return "", &Error{CodeOwner, p}
	case info.Perm&0o022 != 0:
		return "", &Error{CodeWritable, p}
	}
	real, err := fsys.EvalSymlinks(p)
	if err != nil {
		return "", &Error{CodeStat, p}
	}
	return filepath.Clean(real), nil
}

// StateDir is the state directory below a validated home.
func StateDir(home string) string { return filepath.Join(home, StateFolder) }
