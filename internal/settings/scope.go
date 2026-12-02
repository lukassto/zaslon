package settings

import (
	"errors"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// Scope is the settings level a file belongs to.
type Scope string

// Settings scopes, from lowest to highest precedence (managed wins).
const (
	ScopeUser    Scope = "user"
	ScopeProject Scope = "project"
	ScopeLocal   Scope = "local"
	ScopeManaged Scope = "managed"
)

// ReadFS is the read-only view of the file system that inspection needs. It
// is an interface so tests and the doctor can run without a real home
// directory.
type ReadFS interface {
	ReadFile(name string) ([]byte, error)
	ReadDir(name string) ([]fs.DirEntry, error)
	Stat(name string) (fs.FileInfo, error)
	Lstat(name string) (fs.FileInfo, error)
}

// FileSystem is the file access of the installer. internal/osfs implements
// it on the real disk, tests use a fake.
type FileSystem interface {
	ReadFS
	// EvalSymlinks resolves every symlink of a path.
	EvalSymlinks(name string) (string, error)
	// MkdirAll creates a directory and its parents.
	MkdirAll(name string, perm fs.FileMode) error
	// WriteFile replaces a file atomically: a crash leaves the old or the
	// new content.
	WriteFile(name string, data []byte, perm fs.FileMode) error
	// WriteFileExcl creates a file and fails with fs.ErrExist if it exists.
	WriteFileExcl(name string, data []byte, perm fs.FileMode) error
	// CanWrite reports whether the process may create files in a directory
	// (or in the nearest existing parent) without asking for more rights.
	CanWrite(dir string) error
}

// Clock returns the current time. The installer uses it for backup names.
type Clock func() time.Time

// UserFile returns the user settings path. configDir is the value of
// CLAUDE_CONFIG_DIR, which relocates the whole .claude folder, and may be
// empty.
func UserFile(home, configDir string) string {
	c := MustDefaults()
	return c.UserFile(home, configDir)
}

// ProjectFile returns the shared project settings path.
func ProjectFile(projectDir string) string {
	c := MustDefaults()
	return c.ProjectFile(projectDir)
}

// LocalFile returns the project-local settings path.
func LocalFile(projectDir string) string {
	c := MustDefaults()
	return c.LocalFile(projectDir)
}

// ManagedDir returns the system directory of managed settings files for a
// GOOS value. The empty string means the platform has no documented path.
func ManagedDir(goos string) string {
	c := MustDefaults()
	return c.ManagedDir(goos)
}

// ManagedConfigFile returns the managed Zaslon config file for a GOOS value,
// see [Config.ManagedConfigFile].
func ManagedConfigFile(goos string) string {
	c := MustDefaults()
	return c.ManagedConfigFile(goos)
}

// ManagedTarget returns the file Zaslon writes for the managed scope, see
// [Config.ManagedTarget].
func ManagedTarget(goos string) (string, bool) {
	c := MustDefaults()
	return c.ManagedTarget(goos)
}

// Source is one settings document as found on disk.
type Source struct {
	Scope Scope
	Path  string
	// Data is the file content, nil if the file does not exist.
	Data []byte
	// Err is a read error other than "does not exist".
	Err error
}

// Exists reports whether the file was found and read.
func (s Source) Exists() bool { return s.Data != nil }

func readSource(fsys ReadFS, scope Scope, path string) Source {
	data, err := fsys.ReadFile(path)
	src := Source{Scope: scope, Path: path}
	switch {
	case err == nil:
		if data == nil {
			data = []byte{}
		}
		src.Data = data
	case !errors.Is(err, fs.ErrNotExist):
		src.Err = err
	}
	return src
}

// LoadSources reads every settings file Zaslon can see: user, project,
// project-local and the managed file plus its drop-in directory (in the
// order Claude Code merges them: the file first, then *.json alphabetically).
// A missing file gives a Source with nil Data and no error. projectDir may be
// empty to skip the project scopes. managedDir may be empty to skip managed
// settings.
func (c *Config) LoadSources(fsys ReadFS, home, configDir, projectDir, managedDir string) []Source {
	var out []Source
	if home != "" || configDir != "" {
		out = append(out, readSource(fsys, ScopeUser, c.UserFile(home, configDir)))
	}
	if projectDir != "" {
		out = append(out,
			readSource(fsys, ScopeProject, c.ProjectFile(projectDir)),
			readSource(fsys, ScopeLocal, c.LocalFile(projectDir)))
	}
	if managedDir != "" {
		out = append(out, c.managedSources(fsys, managedDir)...)
	}
	return out
}

func (c *Config) managedSources(fsys ReadFS, managedDir string) []Source {
	out := []Source{readSource(fsys, ScopeManaged, filepath.Join(managedDir, c.Files.Managed))}
	dir := filepath.Join(managedDir, c.Files.ManagedDropinDir)
	entries, err := fsys.ReadDir(dir)
	switch {
	case err == nil:
		for _, n := range c.dropinNames(entries) {
			out = append(out, readSource(fsys, ScopeManaged, filepath.Join(dir, n)))
		}
	case !errors.Is(err, fs.ErrNotExist):
		out = append(out, Source{Scope: ScopeManaged, Path: dir, Err: err})
	}
	return out
}

// dropinNames returns the drop-in files the host reads, in merge order.
// Hidden files and other extensions are ignored by the host.
func (c *Config) dropinNames(entries []fs.DirEntry) []string {
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		n := e.Name()
		if e.IsDir() || strings.HasPrefix(n, ".") || !strings.HasSuffix(n, c.Files.DropinSuffix) {
			continue
		}
		names = append(names, n)
	}
	slices.Sort(names)
	return names
}

// LoadSources is [Config.LoadSources] with the embedded configuration.
func LoadSources(fsys ReadFS, home, configDir, projectDir, managedDir string) []Source {
	c := MustDefaults()
	return c.LoadSources(fsys, home, configDir, projectDir, managedDir)
}
