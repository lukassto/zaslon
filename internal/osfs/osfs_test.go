package osfs

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

func TestWriteReadRoundTrip(t *testing.T) {
	p := filepath.Join(t.TempDir(), "a", "b", "f.yml")
	var f FS
	if err := f.WriteFile(p, []byte("one"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := f.WriteFile(p, []byte("two"), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := f.ReadFile(p)
	if err != nil || string(got) != "two" {
		t.Fatalf("got %q, %v", got, err)
	}
	if runtime.GOOS != "windows" {
		fi, _ := os.Stat(p)
		if fi.Mode().Perm() != 0o600 {
			t.Errorf("mode = %v", fi.Mode().Perm())
		}
	}
	entries, _ := os.ReadDir(filepath.Dir(p))
	if len(entries) != 1 {
		t.Errorf("leftover files: %v", entries)
	}
}

func TestReadMissingIsNotExist(t *testing.T) {
	_, err := FS{}.ReadFile(filepath.Join(t.TempDir(), "nope"))
	if !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("err = %v", err)
	}
}

func TestWriteReplacesSymlinkWithoutFollowing(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlinks need privileges on windows")
	}
	dir := t.TempDir()
	victim := filepath.Join(dir, "victim")
	if err := os.WriteFile(victim, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "cfg")
	if err := os.Symlink(victim, link); err != nil {
		t.Fatal(err)
	}
	if err := (FS{}).WriteFile(link, []byte("new"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(victim); string(got) != "keep" {
		t.Errorf("the write went through the link: %q", got)
	}
}

func TestWriteIntoFileAsDirectoryFails(t *testing.T) {
	dir := t.TempDir()
	blocker := filepath.Join(dir, "f")
	if err := os.WriteFile(blocker, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := (FS{}).WriteFile(filepath.Join(blocker, "x"), []byte("a"), 0o600); err == nil {
		t.Error("write below a regular file succeeded")
	}
}

func TestWriteIntoReadOnlyDirectoryFails(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("directory permissions do not stop this user")
	}
	dir := t.TempDir()
	if err := os.Chmod(dir, 0o500); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.Chmod(dir, 0o700) }()
	if err := (FS{}).WriteFile(filepath.Join(dir, "f"), []byte("a"), 0o600); err == nil {
		t.Error("write into a read-only directory succeeded")
	}
}

func TestWriteOverDirectoryFails(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "d")
	if err := os.Mkdir(target, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(target, "x"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := (FS{}).WriteFile(target, []byte("a"), 0o600); err == nil {
		t.Error("renaming a file over a non-empty directory succeeded")
	}
}

func TestFileOperations(t *testing.T) {
	dir := t.TempDir()
	var f FS
	sub := filepath.Join(dir, "a", "b")
	if err := f.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(sub, "f")
	if err := f.WriteFileExcl(p, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := f.WriteFileExcl(p, []byte("y"), 0o600); !errors.Is(err, fs.ErrExist) {
		t.Errorf("second exclusive write: %v", err)
	}
	if err := f.WriteFileExcl(filepath.Join(dir, "no", "f"), nil, 0o600); err == nil {
		t.Error("write into a missing directory must fail")
	}
	q := filepath.Join(sub, "g")
	if err := f.Rename(p, q); err != nil {
		t.Fatal(err)
	}
	if err := f.Rename(p, q); err == nil {
		t.Error("renaming a missing file must fail")
	}
	if err := f.Chmod(q, 0o640); err != nil {
		t.Fatal(err)
	}
	if err := f.Chmod(p, 0o640); err == nil {
		t.Error("chmod of a missing file must fail")
	}
	if entries, err := f.ReadDir(sub); err != nil || len(entries) != 1 {
		t.Errorf("ReadDir: %v %v", entries, err)
	}
	if _, err := f.ReadDir(p); err == nil {
		t.Error("ReadDir of a missing directory must fail")
	}
	link := filepath.Join(dir, "link")
	if err := os.Symlink(q, link); err != nil {
		t.Skip("symlinks unavailable")
	}
	if li, err := f.Lstat(link); err != nil || li.Mode()&fs.ModeSymlink == 0 {
		t.Errorf("Lstat: %v %v", li, err)
	}
	if si, err := f.Stat(link); err != nil || !si.Mode().IsRegular() {
		t.Errorf("Stat: %v %v", si, err)
	}
	want, _ := filepath.EvalSymlinks(q)
	if got, err := f.EvalSymlinks(link); err != nil || got != want {
		t.Errorf("EvalSymlinks: %q %v", got, err)
	}
	if _, err := f.EvalSymlinks(p); err == nil {
		t.Error("EvalSymlinks of a missing file must fail")
	}
	if _, err := f.Stat(p); !errors.Is(err, fs.ErrNotExist) {
		t.Error(err)
	}
	if _, err := f.Lstat(p); !errors.Is(err, fs.ErrNotExist) {
		t.Error(err)
	}
}

func TestCanWrite(t *testing.T) {
	dir := t.TempDir()
	var f FS
	if err := f.CanWrite(dir); err != nil {
		t.Errorf("writable directory: %v", err)
	}
	if err := f.CanWrite(filepath.Join(dir, "missing", "deeper")); err != nil {
		t.Errorf("missing directory below a writable one: %v", err)
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 0 {
		t.Errorf("the probe left files behind: %v", entries)
	}
	file := filepath.Join(dir, "file")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := f.CanWrite(file); err == nil {
		t.Error("a file is not a directory")
	}
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		return
	}
	ro := filepath.Join(dir, "ro")
	if err := os.Mkdir(ro, 0o500); err != nil {
		t.Fatal(err)
	}
	if err := f.CanWrite(ro); err == nil {
		t.Error("a read-only directory must be refused")
	}
	if err := f.CanWrite(filepath.Join(ro, "child")); err == nil {
		t.Error("a missing directory below a read-only one must be refused")
	}
}

func TestReadDirNamesAndEvalSymlinks(t *testing.T) {
	dir := t.TempDir()
	var f FS
	if _, err := f.ReadDirNames(filepath.Join(dir, "nope")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("missing dir: %v", err)
	}
	if err := f.WriteFile(filepath.Join(dir, "a"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	names, err := f.ReadDirNames(dir)
	if err != nil || len(names) != 1 || names[0] != "a" {
		t.Errorf("names = %v, %v", names, err)
	}
	if _, err := f.ReadDirNames(filepath.Join(dir, "a")); err == nil {
		t.Error("a file is not a directory")
	}
	if _, err := f.EvalSymlinks(filepath.Join(dir, "nope")); err == nil {
		t.Error("missing path resolved")
	}
	if r, err := f.EvalSymlinks(dir); err != nil || r == "" {
		t.Errorf("resolve = %q, %v", r, err)
	}
}

func TestOpenStreamsFile(t *testing.T) {
	p := filepath.Join(t.TempDir(), "a.txt")
	if err := os.WriteFile(p, []byte("hello"), 0o600); err != nil {
		t.Fatal(err)
	}
	r, err := (FS{}).Open(p)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = r.Close() }()
	b, _ := io.ReadAll(r)
	if string(b) != "hello" {
		t.Fatalf("got %q", b)
	}
	if _, err := (FS{}).Open(p + ".missing"); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("want not exist, got %v", err)
	}
}

func TestStatTokenChangesWithTheFile(t *testing.T) {
	p := filepath.Join(t.TempDir(), "f")
	if _, _, err := (FS{}).StatToken(p); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("missing file: got %v", err)
	}
	if err := (FS{}).WriteFile(p, []byte("one"), 0o600); err != nil {
		t.Fatal(err)
	}
	size, tok1, err := FS{}.StatToken(p)
	if err != nil || size != 3 {
		t.Fatalf("got %d, %v", size, err)
	}
	if _, again, _ := (FS{}).StatToken(p); again != tok1 {
		t.Error("an unchanged file must keep its token")
	}
	// Same size, mtime set back: the inode of the atomic replace still differs.
	old := time.Now().Add(-time.Hour)
	if err := os.Chtimes(p, old, old); err != nil {
		t.Fatal(err)
	}
	_, tok2, _ := FS{}.StatToken(p)
	if err := (FS{}).WriteFile(p, []byte("two"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(p, old, old); err != nil {
		t.Fatal(err)
	}
	if _, tok3, _ := (FS{}).StatToken(p); tok3 == tok2 && runtime.GOOS != "windows" {
		t.Error("a rewritten file with the same size and mtime must get another token")
	}
}
