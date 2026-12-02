package canarytest

import (
	"errors"
	"io"
	"io/fs"
	"testing"
	"time"
)

func TestReaderIsDeterministic(t *testing.T) {
	a, b, c := make([]byte, 64), make([]byte, 64), make([]byte, 64)
	_, _ = io.ReadFull(NewReader(1), a)
	_, _ = io.ReadFull(NewReader(1), b)
	_, _ = io.ReadFull(NewReader(2), c)
	if string(a) != string(b) || string(a) == string(c) {
		t.Fatal("seed handling wrong")
	}
}

func TestClockSteps(t *testing.T) {
	start := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	now := Clock(start, time.Hour)
	if !now().Equal(start) || !now().Equal(start.Add(time.Hour)) {
		t.Fatal("clock does not step")
	}
}

func TestMemFSBehavesLikeTheDisk(t *testing.T) {
	m := NewMemFS()
	m.PutDir("/d", 0o700)
	if err := m.CreateExcl("/d/f", []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := m.CreateExcl("/d/f", nil, 0o600); !errors.Is(err, fs.ErrExist) {
		t.Fatal(err)
	}
	if err := m.CreateExcl("/none/f", nil, 0o600); !errors.Is(err, fs.ErrNotExist) {
		t.Fatal(err)
	}
	if err := m.WriteAtomic("/none/f", nil, 0o600); !errors.Is(err, fs.ErrNotExist) {
		t.Fatal(err)
	}
	m.PutLink("/d/l", "f")
	m.PutLink("/d/loop", "/d/loop")
	if got, err := m.EvalSymlinks("/d/l"); err != nil || got != "/d/f" {
		t.Fatalf("%q %v", got, err)
	}
	if _, err := m.EvalSymlinks("/d/loop"); err == nil {
		t.Fatal("a link loop must fail")
	}
	if _, err := m.EvalSymlinks("/d/none"); !errors.Is(err, fs.ErrNotExist) {
		t.Fatal(err)
	}
	if _, err := m.ReadRegular("/d/l", 9); !errors.Is(err, fs.ErrInvalid) {
		t.Fatal("symlink read must be refused")
	}
	if _, err := m.ReadRegular("/d/f", 0); !errors.Is(err, fs.ErrInvalid) {
		t.Fatal("oversize must be refused")
	}
	if _, err := m.ReadRegular("/d/none", 9); !errors.Is(err, fs.ErrNotExist) {
		t.Fatal("missing")
	}
	if names, err := m.ReadDir("/d"); err != nil || len(names) != 3 {
		t.Fatalf("%v %v", names, err)
	}
	if _, err := m.ReadDir("/d/f"); err == nil {
		t.Fatal("a file is not a directory")
	}
	if err := m.MakeDir("/new/dir", 0o700); err != nil {
		t.Fatal(err)
	}
	if perm, ok := m.Perm("/new/dir"); !ok || perm != 0o700 {
		t.Fatal("mode")
	}
	m.Unsafe["/new/dir"] = true
	if err := m.CheckDir("/new/dir"); !errors.Is(err, fs.ErrInvalid) {
		t.Fatal(err)
	}
	if err := m.CheckDir("/d/f"); err == nil {
		t.Fatal("file as dir")
	}
	if err := m.Remove("/d/f"); err != nil {
		t.Fatal(err)
	}
	if err := m.Remove("/d/f"); !errors.Is(err, fs.ErrNotExist) {
		t.Fatal(err)
	}
	if _, ok := m.Content("/d/f"); ok {
		t.Fatal("removed file has content")
	}
	if _, ok := m.Perm("/d/f"); ok {
		t.Fatal("removed file has a mode")
	}
	unlock, err := m.Lock("/d/.lock")
	if err != nil {
		t.Fatal(err)
	}
	unlock()
}

func TestMemFSHelpers(t *testing.T) {
	m := NewMemFS()
	m.PutFile("/a/b/f", []byte("x"), 0o640)
	if perm, _ := m.Perm("/a/b/f"); perm != 0o640 {
		t.Fatal("mode")
	}
	if got := m.Names("/a/b"); len(got) != 1 || got[0] != "f" {
		t.Fatal(got)
	}
	if err := m.WriteAtomic("/a/b/f", []byte("y"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got, _ := m.Content("/a/b/f"); string(got) != "y" {
		t.Fatal(got)
	}
	m.PutDir("/a/c", 0o700)
	if _, ok := m.Content("/a/c"); ok {
		t.Fatal("a directory has no content")
	}
	if _, err := m.ReadRegular("/a/c", 5); !errors.Is(err, fs.ErrInvalid) {
		t.Fatal(err)
	}
	if err := m.CheckDir("/none"); !errors.Is(err, fs.ErrNotExist) {
		t.Fatal(err)
	}
}
