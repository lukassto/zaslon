package system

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

// fakeTimer is a clock that only moves when somebody sleeps.
type fakeTimer struct{ now time.Time }

func (f *fakeTimer) Now() time.Time        { return f.now }
func (f *fakeTimer) Sleep(d time.Duration) { f.now = f.now.Add(d) }

func testLocker() (Locker, *fakeTimer) {
	ft := &fakeTimer{now: time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)}
	cfg := LockConfig{Wait: time.Second, BackoffStart: time.Millisecond, BackoffMax: 4 * time.Millisecond, StaleAfter: time.Minute, Poll: time.Millisecond, Mode: 0o600}
	return Locker{Cfg: cfg, Clock: ft}, ft
}

func TestLockExcludesAndTimesOutWithoutRealWaiting(t *testing.T) {
	l, ft := testLocker()
	path := filepath.Join(t.TempDir(), "x.lock")
	unlock, err := l.Lock(path)
	if err != nil {
		t.Fatal(err)
	}
	start := ft.now
	if _, err := l.Lock(path); !errors.Is(err, ErrTimeout) {
		t.Fatalf("second lock = %v, want a timeout", err)
	}
	if waited := ft.now.Sub(start); waited < l.Cfg.Wait {
		t.Errorf("gave up after %v, before the %v deadline", waited, l.Cfg.Wait)
	}
	unlock()
	again, err := l.Lock(path)
	if err != nil {
		t.Fatalf("lock after release: %v", err)
	}
	again()
}

func TestLockReportsOtherErrors(t *testing.T) {
	l, _ := testLocker()
	if _, err := l.Lock(filepath.Join(t.TempDir(), "missing-dir", "x.lock")); err == nil || errors.Is(err, ErrTimeout) {
		t.Errorf("err = %v", err)
	}
}

func TestClockMovesForward(t *testing.T) {
	var c Clock
	before := c.Now()
	c.Sleep(time.Millisecond)
	if !c.Now().After(before) {
		t.Error("the real clock must advance")
	}
}

func TestFSReplaceReadAndRemove(t *testing.T) {
	var f FS
	dir := t.TempDir()
	name := filepath.Join(dir, "a.json")
	if err := f.ReplaceFile(dir, ".tmp-", name, []byte("hello")); err != nil {
		t.Fatal(err)
	}
	got, err := f.ReadLimited(name, 3)
	if err != nil || string(got) != "hell" {
		t.Errorf("ReadLimited = %q, %v: want limit+1 bytes", got, err)
	}
	if err := f.Touch(name, time.Unix(1000, 0)); err != nil {
		t.Fatal(err)
	}
	if fi, _ := f.Lstat(name); fi.ModTime().Unix() != 1000 {
		t.Errorf("mod time = %v", fi.ModTime())
	}
	entries, err := f.ReadDir(dir)
	if err != nil || len(entries) != 1 {
		t.Errorf("ReadDir = %v, %v: a temp file was left behind", entries, err)
	}
	if err := f.Remove(name); err != nil {
		t.Fatal(err)
	}
	if err := f.Remove(name); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("second remove = %v", err)
	}
	if _, err := f.ReadLimited(name, 1); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("read missing = %v", err)
	}
	if _, err := f.Lstat(name); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("lstat missing = %v", err)
	}
	if _, err := f.ReadDir(name); err == nil {
		t.Error("ReadDir of a missing directory must fail")
	}
	if err := f.Touch(name, time.Now()); err == nil {
		t.Error("Touch of a missing file must fail")
	}
	if err := f.ReplaceFile(filepath.Join(dir, "nope"), ".tmp-", name, nil); err == nil {
		t.Error("ReplaceFile into a missing directory must fail")
	}
}

func TestMkdirAllFailsBelowAFile(t *testing.T) {
	var f FS
	file := filepath.Join(t.TempDir(), "f")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := f.MkdirAll(filepath.Join(file, "sub"), 0o700); err == nil {
		t.Error("mkdir below a file must fail")
	}
}

func TestOpenLogRefusesLinksAndNonFiles(t *testing.T) {
	var f FS
	dir := t.TempDir()
	log, err := f.OpenLog(filepath.Join(dir, "a.jsonl"), 0o600)
	if err != nil {
		t.Fatal(err)
	}
	_ = log.Close()
	link := filepath.Join(dir, "link")
	if err := os.Symlink(filepath.Join(dir, "a.jsonl"), link); err != nil {
		t.Skip("symlinks unavailable")
	}
	if _, err := f.OpenLog(link, 0o600); !errors.Is(err, ErrSymlink) {
		t.Errorf("symlink: %v", err)
	}
	if _, err := f.OpenLog(dir, 0o600); err == nil {
		t.Error("a directory is not a log")
	}
	if _, err := f.OpenLog(filepath.Join(dir, "no", "such"), 0o600); err == nil {
		t.Error("a missing directory must fail")
	}
}

func TestCreateExclusiveLinkRename(t *testing.T) {
	var f FS
	dir := t.TempDir()
	a, b, c := filepath.Join(dir, "a"), filepath.Join(dir, "b"), filepath.Join(dir, "c")
	if err := f.CreateExclusive(a, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := f.CreateExclusive(a, []byte("y"), 0o600); !IsExist(err) {
		t.Errorf("second create = %v", err)
	}
	if err := f.Link(a, b); err != nil {
		t.Fatal(err)
	}
	if err := f.Link(a, b); !IsExist(err) {
		t.Errorf("second link = %v", err)
	}
	if err := f.Rename(b, c); err != nil {
		t.Fatal(err)
	}
	if err := f.Rename(b, c); err == nil {
		t.Error("renaming a missing file must fail")
	}
	fi, _ := f.Lstat(c)
	if IsSymlink(fi) {
		t.Error("a hard link is not a symlink")
	}
}

func TestTrust(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("permission bits and ownership have no meaning here")
	}
	var tr Trust
	dir := t.TempDir()
	fi, _ := os.Lstat(dir)
	if got := tr.Reason(fi); got != "" {
		t.Errorf("own private temp dir: %q", got)
	}
	if err := os.Chmod(dir, 0o777); err != nil {
		t.Fatal(err)
	}
	fi, _ = os.Lstat(dir)
	if got := tr.Reason(fi); got != ReasonWorldWritable {
		t.Errorf("world writable dir: %q", got)
	}
	if os.Geteuid() == 0 {
		return
	}
	root, _ := os.Lstat(string(filepath.Separator))
	if got := tr.Reason(root); got != ReasonOtherUser {
		t.Errorf("root directory: %q", got)
	}
}

func TestMkdirAllCreatesNestedDirectories(t *testing.T) {
	var f FS
	dir := filepath.Join(t.TempDir(), "a", "b")
	if err := f.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if fi, err := os.Stat(dir); err != nil || !fi.IsDir() {
		t.Errorf("directory not created: %v", err)
	}
}

func TestReadLimitedOfADirectoryFails(t *testing.T) {
	var f FS
	if _, err := f.ReadLimited(t.TempDir(), 10); err == nil {
		t.Error("reading a directory must fail")
	}
}

func TestCreateExclusiveInMissingDirectoryFails(t *testing.T) {
	var f FS
	if err := f.CreateExclusive(filepath.Join(t.TempDir(), "no", "file"), nil, 0o600); err == nil {
		t.Error("creating below a missing directory must fail")
	}
}

func TestOpenReadsAndReportsMissingFiles(t *testing.T) {
	var f FS
	name := filepath.Join(t.TempDir(), "f")
	if err := os.WriteFile(name, []byte("data"), 0o600); err != nil {
		t.Fatal(err)
	}
	r, err := f.Open(name)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = r.Close() }()
	if got, _ := io.ReadAll(r); string(got) != "data" {
		t.Errorf("content = %q", got)
	}
	if _, err := f.Open(name + "x"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("missing file = %v", err)
	}
}
