package osdisk

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
)

func skipWithoutModes(t *testing.T) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("permission bits are not meaningful here")
	}
}

func TestCreateExclModesAndRefusals(t *testing.T) {
	skipWithoutModes(t)
	var d Disk
	dir := t.TempDir()
	path := filepath.Join(dir, "decoy")
	if err := d.CreateExcl(path, []byte("one"), 0o600); err != nil {
		t.Fatal(err)
	}
	if fi, _ := os.Stat(path); fi.Mode().Perm() != 0o600 {
		t.Fatalf("mode %o", fi.Mode().Perm())
	}
	if err := d.CreateExcl(path, []byte("two"), 0o600); !errors.Is(err, fs.ErrExist) {
		t.Fatalf("overwrite: %v", err)
	}
	target := filepath.Join(dir, "target")
	link := filepath.Join(dir, "link")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	if err := d.CreateExcl(link, []byte("x"), 0o600); !errors.Is(err, fs.ErrExist) {
		t.Fatalf("dangling symlink must be refused: %v", err)
	}
	if _, err := os.Lstat(target); err == nil {
		t.Fatal("the write went through the link")
	}
}

func TestCreateExclUmaskCannotWeakenMode(t *testing.T) {
	skipWithoutModes(t)
	var d Disk
	path := filepath.Join(t.TempDir(), "f")
	if err := d.CreateExcl(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if fi, _ := os.Stat(path); fi.Mode().Perm() != 0o600 {
		t.Fatalf("mode %o", fi.Mode().Perm())
	}
}

func TestWriteAtomicReplacesAndLeavesNoTemp(t *testing.T) {
	var d Disk
	dir := t.TempDir()
	path := filepath.Join(dir, "rec")
	for _, text := range []string{"old", "new"} {
		if err := d.WriteAtomic(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	got, err := d.ReadRegular(path, 100)
	if err != nil || string(got) != "new" {
		t.Fatalf("%q %v", got, err)
	}
	names, _ := d.ReadDir(dir)
	if len(names) != 1 {
		t.Fatalf("temporary files left: %v", names)
	}
	if err := d.WriteAtomic(filepath.Join(dir, "no", "such", "x"), nil, 0o600); err == nil {
		t.Fatal("writing into a missing directory must fail")
	}
}

func TestWriteAtomicReplacesSymlinkWithoutFollowing(t *testing.T) {
	skipWithoutModes(t)
	var d Disk
	dir := t.TempDir()
	victim := filepath.Join(dir, "victim")
	if err := os.WriteFile(victim, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "rec")
	if err := os.Symlink(victim, link); err != nil {
		t.Fatal(err)
	}
	if err := d.WriteAtomic(link, []byte("new"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(victim); string(got) != "keep" {
		t.Fatal("the link target was overwritten")
	}
}

func TestReadRegularRefusals(t *testing.T) {
	skipWithoutModes(t)
	var d Disk
	dir := t.TempDir()
	file := filepath.Join(dir, "f")
	if err := os.WriteFile(file, []byte("12345"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := d.ReadRegular(file, 4); !errors.Is(err, fs.ErrInvalid) {
		t.Fatalf("oversized: %v", err)
	}
	if got, err := d.ReadRegular(file, 5); err != nil || string(got) != "12345" {
		t.Fatalf("%q %v", got, err)
	}
	link := filepath.Join(dir, "l")
	if err := os.Symlink(file, link); err != nil {
		t.Fatal(err)
	}
	if _, err := d.ReadRegular(link, 10); err == nil {
		t.Fatal("symlink must be refused")
	}
	if _, err := d.ReadRegular(dir, 10); err == nil {
		t.Fatal("directory must be refused")
	}
	if _, err := d.ReadRegular(filepath.Join(dir, "none"), 10); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("missing: %v", err)
	}
}

func TestCheckAndMakeDir(t *testing.T) {
	skipWithoutModes(t)
	var d Disk
	base := t.TempDir()
	dir := filepath.Join(base, "a", "b")
	if err := d.CheckDir(dir); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("missing: %v", err)
	}
	if err := d.MakeDir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if fi, _ := os.Stat(dir); fi.Mode().Perm() != 0o700 {
		t.Fatalf("mode %o", fi.Mode().Perm())
	}
	if err := d.MakeDir(dir, 0o700); err != nil {
		t.Fatalf("existing safe dir: %v", err)
	}
	if err := os.Chmod(dir, 0o770); err != nil {
		t.Fatal(err)
	}
	if err := d.CheckDir(dir); !errors.Is(err, fs.ErrInvalid) {
		t.Fatalf("group writable: %v", err)
	}
	if err := d.MakeDir(dir, 0o700); err == nil {
		t.Fatal("MakeDir must not accept an unsafe existing directory")
	}
	link := filepath.Join(base, "link")
	if err := os.Symlink(dir, link); err != nil {
		t.Fatal(err)
	}
	if err := d.CheckDir(link); !errors.Is(err, fs.ErrInvalid) {
		t.Fatalf("symlink: %v", err)
	}
	file := filepath.Join(base, "file")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := d.CheckDir(file); !errors.Is(err, fs.ErrInvalid) {
		t.Fatalf("file: %v", err)
	}
	if err := d.MakeDir(filepath.Join(file, "sub"), 0o700); err == nil {
		t.Fatal("cannot create below a file")
	}
}

func TestEvalSymlinksReadDirRemove(t *testing.T) {
	var d Disk
	dir := t.TempDir()
	target := filepath.Join(dir, "target")
	if err := os.WriteFile(target, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "link")
	if err := os.Symlink(target, link); err != nil && runtime.GOOS != "windows" {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" {
		got, err := d.EvalSymlinks(link)
		want, _ := filepath.EvalSymlinks(target)
		if err != nil || got != want {
			t.Fatalf("%q %v", got, err)
		}
		if err := d.Remove(link); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(target); err != nil {
			t.Fatal("removing a link removed its target")
		}
	}
	if _, err := d.EvalSymlinks(filepath.Join(dir, "none")); err == nil {
		t.Fatal("missing path must fail")
	}
	if _, err := d.ReadDir(filepath.Join(dir, "none")); err == nil {
		t.Fatal("missing dir must fail")
	}
	if err := d.Remove(filepath.Join(dir, "none")); !errors.Is(err, fs.ErrNotExist) {
		t.Fatal(err)
	}
}

func TestLockExcludesGoroutines(t *testing.T) {
	var d Disk
	path := filepath.Join(t.TempDir(), ".lock")
	var inside, overlaps atomic.Int32
	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			unlock, err := d.Lock(path)
			if err != nil {
				t.Error(err)
				return
			}
			if inside.Add(1) > 1 {
				overlaps.Add(1)
			}
			inside.Add(-1)
			unlock()
		}()
	}
	wg.Wait()
	if overlaps.Load() != 0 {
		t.Fatal("two holders at once")
	}
	if _, err := d.Lock(filepath.Join(t.TempDir(), "no", "dir", "lock")); err == nil {
		t.Fatal("lock in a missing directory must fail")
	}
}

func TestLockRefusesSymlink(t *testing.T) {
	skipWithoutModes(t)
	var d Disk
	dir := t.TempDir()
	if err := os.Symlink(filepath.Join(dir, "x"), filepath.Join(dir, ".lock")); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Lock(filepath.Join(dir, ".lock")); err == nil || !strings.Contains(err.Error(), "lock") {
		t.Fatalf("got %v", err)
	}
}

func TestLockGivesUpAfterTheBudget(t *testing.T) {
	d := Disk{LockAttempts: 3, LockBackoff: 1}
	path := filepath.Join(t.TempDir(), ".lock")
	unlock, err := d.Lock(path)
	if err != nil {
		t.Fatal(err)
	}
	defer unlock()
	if _, err := d.Lock(path); err == nil {
		t.Fatal("a held lock must time out")
	}
}

func TestCreateExclInMissingDirectory(t *testing.T) {
	if err := (Disk{}).CreateExcl(filepath.Join(t.TempDir(), "no", "f"), nil, 0o600); err == nil {
		t.Fatal("must fail")
	}
}

func TestWriteAtomicFailsWhenTargetIsADirectory(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "d")
	if err := os.MkdirAll(filepath.Join(target, "inner"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := (Disk{}).WriteAtomic(target, []byte("x"), 0o600); err == nil {
		t.Fatal("renaming over a non-empty directory must fail")
	}
	names, _ := (Disk{}).ReadDir(dir)
	if len(names) != 1 {
		t.Fatalf("temporary file left behind: %v", names)
	}
}
