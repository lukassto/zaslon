package notify

import (
	"io/fs"
)

// FS is the file access of the outbox, the state and the credential files. The
// composition root supplies the real one. WriteFile must replace the file
// atomically (a crash leaves the old or the new content) and create missing
// directories, and WriteFileExcl must fail with an error that matches
// fs.ErrExist when the file is there.
type FS interface {
	ReadFile(name string) ([]byte, error)
	WriteFile(name string, data []byte, perm fs.FileMode) error
	WriteFileExcl(name string, data []byte, perm fs.FileMode) error
	ReadDir(name string) ([]fs.DirEntry, error)
	Stat(name string) (fs.FileInfo, error)
	Remove(name string) error
	MkdirAll(name string, perm fs.FileMode) error
}

// validName accepts the names of channels and keychain entries: letters,
// digits, dot, dash and underscore.
func validName(s string, maxRunes int) bool {
	if s == "" || len(s) > maxRunes {
		return false
	}
	for _, r := range s {
		if !isNameRune(r) {
			return false
		}
	}
	return true
}

func isNameRune(r rune) bool {
	return r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '.' || r == '-' || r == '_'
}
