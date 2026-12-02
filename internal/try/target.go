package try

import (
	"errors"
	"io/fs"
	"path/filepath"
	"strings"
)

// FS is the file access of [Setup] and [CheckTarget]. It is small on purpose:
// WriteFile must create missing parent directories.
type FS interface {
	WriteFile(name string, data []byte, perm fs.FileMode) error
	// ReadDirNames lists the entries of a directory. It returns an error
	// that matches [fs.ErrNotExist] when the path is absent.
	ReadDirNames(name string) ([]string, error)
	// EvalSymlinks resolves links like filepath.EvalSymlinks.
	EvalSymlinks(name string) (string, error)
}

// Guard says which places a sandbox may never be in.
type Guard struct {
	// Home is the home directory, ConfigDir the user config directory, Cwd the
	// working directory that relative targets are resolved against.
	Home, ConfigDir, Cwd string
	// GOOS decides whether paths compare without case.
	GOOS string
}

// Refusal codes of [RefusalError].
const (
	RefuseEmpty       = "empty"
	RefuseHome        = "home"
	RefuseCredentials = "credentials"
	RefuseSystem      = "system"
	RefuseNotEmpty    = "not_empty"
	RefuseNotDir      = "not_dir"
)

// RefusalError says why a target directory was refused.
type RefusalError struct {
	// Code is one of the Refuse constants.
	Code string
	Path string
}

// Error implements error.
func (e *RefusalError) Error() string { return "try: refused " + e.Path + " (" + e.Code + ")" }

// credentialDirs are the places below the home directory that hold secrets or
// the settings of tools that guard them.
func credentialDirs() []string {
	return []string{".ssh", ".aws", ".config", ".gnupg", ".kube", ".docker", ".claude"}
}

// systemRoots are directories nobody may put a sandbox in.
func systemRoots() []string {
	return []string{
		"/etc", "/usr", "/bin", "/sbin", "/lib", "/lib64", "/boot", "/dev", "/proc", "/sys", "/root",
		"/System", "/Library", "/Applications", "/private/etc", "/var", "/private/var",
	}
}

// systemExceptions are places below a system root that are made for scratch work.
func systemExceptions() []string {
	return []string{"/var/folders", "/private/var/folders", "/var/tmp", "/private/var/tmp"}
}

// CheckTarget validates the directory for a sandbox and returns its absolute
// clean path. A directory that does not exist, or exists and is empty, passes
// unless it is the home directory, one of its parents, a credential directory
// or a system path. Links are resolved first, so a link cannot smuggle the
// sandbox into a refused place.
func CheckTarget(fsys FS, g Guard, dir string) (string, error) {
	if strings.TrimSpace(dir) == "" {
		return "", &RefusalError{Code: RefuseEmpty, Path: dir}
	}
	abs := filepath.Clean(dir)
	if !filepath.IsAbs(abs) {
		abs = filepath.Join(g.Cwd, abs)
	}
	for _, c := range []string{abs, followLinks(fsys, abs)} {
		if code := forbidden(g, c); code != "" {
			return "", &RefusalError{Code: code, Path: abs}
		}
	}
	names, err := fsys.ReadDirNames(abs)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return abs, nil
	case err != nil:
		return "", &RefusalError{Code: RefuseNotDir, Path: abs}
	case len(names) > 0:
		return "", &RefusalError{Code: RefuseNotEmpty, Path: abs}
	}
	return abs, nil
}

// followLinks follows links in the longest existing prefix of p and appends the
// part that does not exist yet.
func followLinks(fsys FS, p string) string {
	rest := ""
	for cur := p; ; {
		if r, err := fsys.EvalSymlinks(cur); err == nil {
			return filepath.Join(r, rest)
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return p
		}
		rest = filepath.Join(filepath.Base(cur), rest)
		cur = parent
	}
}

// forbidden returns the refusal code for a path, or "" when it is acceptable.
func forbidden(g Guard, p string) string {
	fold := g.GOOS == "darwin" || g.GOOS == "windows"
	p = norm(p, fold)
	home := norm(g.Home, fold)
	switch {
	case p == "/" || filepath.Dir(p) == p:
		return RefuseSystem
	case home != "" && (p == home || within(home, p)):
		return RefuseHome
	case inCredentialDir(p, home, norm(g.ConfigDir, fold)):
		return RefuseCredentials
	}
	return systemCode(p, fold)
}

// inCredentialDir reports whether p is in a credential directory of home or in the config directory.
func inCredentialDir(p, home, config string) bool {
	if config != "" && within(p, config) {
		return true
	}
	for _, d := range credentialDirs() {
		if home != "" && within(p, filepath.Join(home, d)) {
			return true
		}
	}
	return false
}

func systemCode(p string, fold bool) string {
	for _, e := range systemExceptions() {
		if within(p, norm(e, fold)) {
			return ""
		}
	}
	for _, r := range systemRoots() {
		if within(p, norm(r, fold)) {
			return RefuseSystem
		}
	}
	return ""
}

func norm(p string, fold bool) string {
	if p == "" {
		return ""
	}
	p = filepath.Clean(p)
	if fold {
		p = strings.ToLower(p)
	}
	return p
}

// within reports whether p is root or below it.
func within(p, root string) bool {
	if p == root {
		return true
	}
	return strings.HasPrefix(p, strings.TrimSuffix(root, string(filepath.Separator))+string(filepath.Separator))
}
