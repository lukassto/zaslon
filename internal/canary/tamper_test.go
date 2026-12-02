package canary

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// tamper rewrites the record of c through edit and returns the new bytes.
func tamper(t *testing.T, e *env, c Canary, edit func(map[string]any)) {
	t.Helper()
	path := e.store.recordPath(c.ID)
	raw, ok := e.fs.Content(path)
	if !ok {
		t.Fatal("record missing")
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	edit(m)
	out, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	e.fs.PutFile(path, out, 0o600)
}

func TestTamperedRecordsAreReportedAndSkipped(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fixtures use POSIX paths (/p, /opt, /work), which are not absolute on Windows")
	}
	cases := map[string]func(map[string]any){
		"anchor swapped (hash mismatch)": func(m map[string]any) { m["anchors"] = []any{"AAAAAAAAAAAAAAAAAAAA"} },
		"anchor with quote":              func(m map[string]any) { m["anchors"] = []any{"abc\"defghijklmnop"} },
		"no anchors":                     func(m map[string]any) { m["anchors"] = []any{} },
		"too many anchors":               func(m map[string]any) { m["anchors"] = make([]any, 500) },
		"unknown field":                  func(m map[string]any) { m["extra"] = 1 },
		"version":                        func(m map[string]any) { m["v"] = 7 },
		"other id":                       func(m map[string]any) { m["id"] = "cn_" + strings.Repeat("b", 10) },
		"relative path":                  func(m map[string]any) { m["path"] = "rel/path" },
		"unclean path":                   func(m map[string]any) { m["path"] = "/a/../b" },
		"control in path":                func(m map[string]any) { m["path"] = "/a/\u0007b" },
		"bad file sum":                   func(m map[string]any) { m["file_sum"] = "zz" },
		"zero time":                      func(m map[string]any) { m["created_at"] = "0001-01-01T00:00:00Z" },
		"bad kind":                       func(m map[string]any) { m["kind"] = "../x" },
		"wrong type":                     func(m map[string]any) { m["ignored"] = "yes" },
	}
	for name, edit := range cases {
		t.Run(name, func(t *testing.T) {
			e := newEnv(t, 1)
			bad := e.plant(t, "env-bundle", "")
			good := e.plant(t, "api-key", "")
			tamper(t, e, bad, edit)
			snap, err := e.store.Load()
			if !Is(err, IDRegistryCorrupt) {
				t.Fatalf("want corrupt, got %v", err)
			}
			if got := snap.Canaries(); len(got) != 1 || got[0].ID != good.ID {
				t.Fatalf("the valid record must survive: %+v", got)
			}
			if !strings.Contains(err.Error(), bad.ID) {
				t.Fatalf("error should name the file: %v", err)
			}
		})
	}
}

func TestRecordUnreadableShapes(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fixtures use POSIX paths (/p, /opt, /work), which are not absolute on Windows")
	}
	e := newEnv(t, 1)
	good := e.plant(t, "api-key", "")
	raw, _ := e.fs.Content(e.store.recordPath(good.ID))
	other := func(tail string) string { return "cn_" + strings.Repeat(tail, 10) }
	e.fs.PutFile(e.store.recordPath(other("c")), append(bytes.Clone(raw), []byte(" {}")...), 0o600)
	e.fs.PutFile(e.store.recordPath(other("d")), bytes.Repeat([]byte("x"), int(e.cfg.Limits.MaxRecordBytes)+1), 0o600)
	e.fs.PutLink(e.store.recordPath(other("e")), e.store.recordPath(good.ID))
	e.fs.PutFile(e.store.recordPath(other("f")), []byte("{"), 0o600)
	e.fs.PutFile(e.store.recordPath("not-an-id"), raw, 0o600)
	e.fs.PutFile(filepath.Join(stateDir, "stray.txt"), []byte("ignored"), 0o600)
	snap, err := e.store.Load()
	if !Is(err, IDRegistryCorrupt) || !strings.Contains(err.Error(), "5 canary record") {
		t.Fatalf("got %v", err)
	}
	if len(snap.Canaries()) != 1 {
		t.Fatalf("%+v", snap.Canaries())
	}
}

func TestUnsafeStateDirectoryFailsClosed(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fixtures use POSIX paths (/p, /opt, /work), which are not absolute on Windows")
	}
	e := newEnv(t, 1)
	e.plant(t, "api-key", "")
	e.fs.Unsafe[stateDir] = true
	snap, err := e.store.Load()
	if !Is(err, IDRegistryDir) || len(snap.Canaries()) != 0 {
		t.Fatalf("%v", err)
	}
	if _, err := e.store.Plant(Spec{Kind: "api-key", Dir: workDir, Name: "n"}); !Is(err, IDRegistryDir) {
		t.Fatalf("plant into an unsafe state dir: %v", err)
	}
}

func TestMoreRecordsThanTheLimitAreCorrupt(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fixtures use POSIX paths (/p, /opt, /work), which are not absolute on Windows")
	}
	e := newEnv(t, 1)
	for i := range 3 {
		e.plant(t, "api-key", string(rune('a'+i)))
	}
	e.store.cfg.Limits.MaxCanaries = 2
	snap, err := e.store.Load()
	if !Is(err, IDRegistryCorrupt) || len(snap.Canaries()) != 2 {
		t.Fatalf("%v %d", err, len(snap.Canaries()))
	}
}

func TestMissingStateDirectoryIsEmptyNotCorrupt(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fixtures use POSIX paths (/p, /opt, /work), which are not absolute on Windows")
	}
	e := newEnv(t, 1)
	if _, err := e.store.Load(); err != nil {
		t.Fatal(err)
	}
}

func TestReadDirFailureIsAnError(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fixtures use POSIX paths (/p, /opt, /work), which are not absolute on Windows")
	}
	e, ff := faultEnv(t)
	e.plant(t, "api-key", "")
	ff.failRead = ".json"
	snap, err := e.store.Load()
	if !Is(err, IDRegistryCorrupt) || len(snap.Canaries()) != 0 {
		t.Fatalf("%v", err)
	}
}

func TestErrorsNeverCarryAnchors(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fixtures use POSIX paths (/p, /opt, /work), which are not absolute on Windows")
	}
	e := newEnv(t, 1)
	c := e.plant(t, "env-bundle", "")
	raw, _ := e.fs.Content(e.store.recordPath(c.ID))
	var r record
	if err := json.Unmarshal(raw, &r); err != nil {
		t.Fatal(err)
	}
	tamper(t, e, c, func(m map[string]any) { m["file_sum"] = "bad" })
	_, err := e.store.Load()
	for _, a := range r.Anchors {
		if strings.Contains(err.Error(), a) {
			t.Fatal("an anchor leaked into an error message")
		}
	}
}
