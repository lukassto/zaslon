package canary

import (
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestRemoveUnchangedDecoy(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fixtures use POSIX paths (/p, /opt, /work), which are not absolute on Windows")
	}
	e := newEnv(t, 1)
	ignore := filepath.Join(workDir, ".gitignore")
	e.fs.PutFile(ignore, []byte("dist\n"), 0o644)
	c := e.plant(t, "env-bundle", "")
	r, err := e.store.Remove(c.ID)
	if err != nil || r.File != FileRemoved || r.Canary.ID != c.ID {
		t.Fatalf("%+v %v", r, err)
	}
	if _, ok := e.fs.Content(c.Path); ok {
		t.Fatal("decoy still there")
	}
	if got, _ := e.fs.Content(ignore); string(got) != "dist\n" {
		t.Fatalf("ignore file not restored: %q", got)
	}
	if list, _ := e.store.List(); len(list) != 0 {
		t.Fatal("still registered")
	}
}

func TestRemoveKeepsChangedFile(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fixtures use POSIX paths (/p, /opt, /work), which are not absolute on Windows")
	}
	e := newEnv(t, 1)
	c := e.plant(t, "api-key", "")
	e.fs.PutFile(c.Path, []byte("something the person wrote here"), 0o600)
	r, err := e.store.Remove(c.ID)
	if err != nil || r.File != FileChanged {
		t.Fatalf("%+v %v", r, err)
	}
	if body, ok := e.fs.Content(c.Path); !ok || !strings.Contains(string(body), "person") {
		t.Fatal("a changed file must stay")
	}
	if list, _ := e.store.List(); len(list) != 0 {
		t.Fatal("registration must go either way")
	}
	if got, _ := e.fs.Content(filepath.Join(workDir, ".gitignore")); !strings.Contains(string(got), "/.api_key") {
		t.Fatal("the ignore entry protects a file that still exists")
	}
}

func TestRemoveDoesNotFollowReplacedFile(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fixtures use POSIX paths (/p, /opt, /work), which are not absolute on Windows")
	}
	e := newEnv(t, 1)
	c := e.plant(t, "api-key", "")
	mustRemove(t, e, c.Path)
	e.fs.PutFile("/work/precious", []byte("precious"), 0o600)
	e.fs.PutLink(c.Path, "/work/precious")
	r, err := e.store.Remove(c.ID)
	if err != nil || r.File != FileChanged {
		t.Fatalf("%+v %v", r, err)
	}
	if _, ok := e.fs.Content("/work/precious"); !ok {
		t.Fatal("the link target was removed")
	}
}

func TestRemoveMissingFile(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fixtures use POSIX paths (/p, /opt, /work), which are not absolute on Windows")
	}
	e := newEnv(t, 1)
	c := e.plant(t, "api-key", "")
	mustRemove(t, e, c.Path)
	if r, err := e.store.Remove(c.ID); err != nil || r.File != FileMissing {
		t.Fatalf("%+v %v", r, err)
	}
}

func TestRemoveRefusesBadAndUnknownIDs(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fixtures use POSIX paths (/p, /opt, /work), which are not absolute on Windows")
	}
	e := newEnv(t, 1)
	for _, id := range []string{"", "../x", "cn_/../../etc", "cn_short", "x_abcdefghij", "cn_ABCDEFGHIJ"} {
		if _, err := e.store.Remove(id); !Is(err, IDRecordID) {
			t.Errorf("%q: %v", id, err)
		}
	}
	if _, err := e.store.Remove("cn_" + strings.Repeat("a", 10)); !Is(err, IDRecordMissing) {
		t.Fatalf("got %v", err)
	}
}

func TestRemoveErrorPaths(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fixtures use POSIX paths (/p, /opt, /work), which are not absolute on Windows")
	}
	e, ff := faultEnv(t)
	c := e.plant(t, "api-key", "")
	ff.failRemove = ".api_key"
	if _, err := e.store.Remove(c.ID); !Is(err, IDRemoveFile) {
		t.Fatalf("file: %v", err)
	}
	ff.failRemove = ".json"
	if _, err := e.store.Remove(c.ID); !Is(err, IDRemoveRecord) {
		t.Fatalf("record: %v", err)
	}
	ff.failRemove, ff.failRead = "", ".gitignore"
	e.fs.PutFile(c.Path, []byte("x"), 0o600)
	mustRemove(t, e, c.Path)
	if _, err := e.store.Remove(c.ID); !Is(err, IDRemoveIgnore) {
		t.Fatalf("ignore read: %v", err)
	}
	ff.failRead, ff.failWrite = "", ".gitignore"
	e.fs.PutFile(filepath.Join(workDir, ".gitignore"), []byte("/.api_key\n"), 0o644)
	if _, err := e.store.Remove(c.ID); !Is(err, IDRemoveIgnore) {
		t.Fatalf("ignore write: %v", err)
	}
	ff.failWrite = ""
	mustRemove(t, e, filepath.Join(workDir, ".gitignore"))
	if r, err := e.store.Remove(c.ID); err != nil || r.File != FileMissing {
		t.Fatalf("a vanished ignore file is fine: %+v %v", r, err)
	}
}

func TestDropLine(t *testing.T) {
	got, ok := dropLine("a\n/.env.local\r\nb\n/.env.local", "/.env.local")
	if !ok || got != "a\nb\n" {
		t.Fatalf("%q %v", got, ok)
	}
	if _, ok := dropLine("a\nb", "/c"); ok {
		t.Fatal("found a line that is not there")
	}
}

func mustRemove(t *testing.T, e *env, path string) {
	t.Helper()
	if err := e.fs.Remove(path); err != nil {
		t.Fatal(err)
	}
}
