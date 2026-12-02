package try

import (
	"errors"
	"io/fs"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// memFS is a fake file system: dirs maps a directory to its entries, links
// maps a path to its target, files records the writes.
type memFS struct {
	dirs  map[string][]string
	links map[string]string
	files map[string]string
	modes map[string]fs.FileMode
	werr  error
}

func newMem() *memFS {
	return &memFS{dirs: map[string][]string{}, links: map[string]string{}, files: map[string]string{}, modes: map[string]fs.FileMode{}}
}

func (m *memFS) WriteFile(name string, data []byte, perm fs.FileMode) error {
	if m.werr != nil {
		return m.werr
	}
	m.files[name], m.modes[name] = string(data), perm
	return nil
}

func (m *memFS) ReadDirNames(name string) ([]string, error) {
	if d, ok := m.dirs[name]; ok {
		return d, nil
	}
	if _, ok := m.files[name]; ok {
		return nil, errors.New("not a directory")
	}
	return nil, fs.ErrNotExist
}

func (m *memFS) EvalSymlinks(name string) (string, error) {
	if t, ok := m.links[name]; ok {
		return t, nil
	}
	if _, ok := m.dirs[name]; ok {
		return name, nil
	}
	return "", fs.ErrNotExist
}

var guard = Guard{Home: "/home/u", ConfigDir: "/home/u/.config", Cwd: "/work", GOOS: "linux"}

func TestCheckTarget(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fixtures use POSIX paths (/p, /opt, /work), which are not absolute on Windows")
	}
	m := newMem()
	m.dirs["/work/empty"] = nil
	m.dirs["/work/full"] = []string{"a"}
	m.files["/work/file"] = "x"
	m.links["/work/sneaky"] = "/home/u/.ssh"
	m.dirs["/home/u/.ssh"] = nil
	cases := []struct {
		dir, want, code string
	}{
		{"/work/new", "/work/new", ""},
		{"new", "/work/new", ""},
		{"/work/empty", "/work/empty", ""},
		{"/work/x/../new", "/work/new", ""},
		{"/home/u/projects/try", "/home/u/projects/try", ""},
		{"/tmp/try", "/tmp/try", ""},
		{"/var/folders/ab/try", "/var/folders/ab/try", ""},
		{"/private/var/folders/ab/try", "/private/var/folders/ab/try", ""},
		{"", "", RefuseEmpty},
		{"  ", "", RefuseEmpty},
		{"/home/u", "", RefuseHome},
		{"/home", "", RefuseHome},
		{"/", "", RefuseSystem},
		{"/home/u/.ssh", "", RefuseCredentials},
		{"/home/u/.aws/x/y", "", RefuseCredentials},
		{"/home/u/.config", "", RefuseCredentials},
		{"/home/u/.config/zaslon", "", RefuseCredentials},
		{"/home/u/.claude/try", "", RefuseCredentials},
		{"/etc", "", RefuseSystem},
		{"/etc/zaslon", "", RefuseSystem},
		{"/usr/local/try", "", RefuseSystem},
		{"/var/lib/try", "", RefuseSystem},
		{"/work/full", "", RefuseNotEmpty},
		{"/work/file", "", RefuseNotDir},
		{"/work/sneaky/try", "", RefuseCredentials},
	}
	for _, tc := range cases {
		got, err := CheckTarget(m, guard, tc.dir)
		var re *RefusalError
		switch {
		case tc.code == "" && (err != nil || got != tc.want):
			t.Errorf("%q: got %q, %v", tc.dir, got, err)
		case tc.code != "" && (!errors.As(err, &re) || re.Code != tc.code):
			t.Errorf("%q: err = %v, want %s", tc.dir, err, tc.code)
		case re != nil && !strings.Contains(re.Error(), tc.code):
			t.Errorf("error text %q", re.Error())
		}
	}
}

func TestCheckTargetFoldsCaseOnMac(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fixtures use POSIX paths (/p, /opt, /work), which are not absolute on Windows")
	}
	g := guard
	g.GOOS = "darwin"
	if _, err := CheckTarget(newMem(), g, "/HOME/U/.SSH/try"); err == nil {
		t.Error("case variant of a credential directory passed")
	}
	g.GOOS = "linux"
	if _, err := CheckTarget(newMem(), g, "/HOME/U/.SSH/try"); err != nil {
		t.Errorf("linux is case sensitive: %v", err)
	}
}

func TestCheckTargetWithoutHome(t *testing.T) {
	if _, err := CheckTarget(newMem(), Guard{Cwd: "/work", GOOS: "linux"}, "try"); err != nil {
		t.Error(err)
	}
}

func TestWithin(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fixtures use POSIX paths (/p, /opt, /work), which are not absolute on Windows")
	}
	if !within("/a/b", "/a") || within("/ab", "/a") || !within("/a", "/a") || !within("/a/b", "/") {
		t.Error("within")
	}
	_ = filepath.Separator
}
