//go:build !windows

// The popup runs on macOS. Its runtime tests need a POSIX host (/bin/sh, flock,
// executable scripts); on Windows the popup refuses to run, see store/sys_other.go.

package store

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type clockBox struct{ now float64 }

func (c *clockBox) read() float64 { return c.now }

func newWindows(t *testing.T) (Windows, *clockBox, *[]string) {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "state")
	clk := &clockBox{now: 1000}
	var warns []string
	return NewWindows(dir, clk.read, 480, func(r string) { warns = append(warns, r) }), clk, &warns
}

func TestShapeAndProjectWindows(t *testing.T) {
	w, clk, _ := newWindows(t)
	if err := w.Add("/p", "Bash", "git push", 60); err != nil {
		t.Fatal(err)
	}
	if err := w.AddProject("/p", 30); err != nil {
		t.Fatal(err)
	}
	if got, ok := w.Find("/p", "Bash", "git push"); !ok || got.MinutesLeft(clk.now) != 60 {
		t.Errorf("find = %+v %v", got, ok)
	}
	if _, ok := w.Find("/p", "Bash", "git pull"); ok {
		t.Error("another shape matched")
	}
	if _, ok := w.Find("/q", "Bash", "git push"); ok {
		t.Error("another project matched")
	}
	if got, ok := w.FindProject("/p"); !ok || got.MinutesLeft(clk.now) != 30 {
		t.Errorf("project window = %+v %v", got, ok)
	}
	if len(w.ForProject("/p")) != 2 {
		t.Error("ForProject")
	}
	clk.now += 31 * 60
	if _, ok := w.FindProject("/p"); ok {
		t.Error("project window did not expire")
	}
	clk.now += 40 * 60
	if len(w.List()) != 0 {
		t.Error("windows did not expire")
	}
}

func TestWindowLengthIsCappedAndReplaced(t *testing.T) {
	w, clk, _ := newWindows(t)
	if err := w.Add("/p", "Bash", "ls", 100000); err != nil {
		t.Fatal(err)
	}
	if got, _ := w.Find("/p", "Bash", "ls"); got.MinutesLeft(clk.now) != 480 {
		t.Errorf("minutes = %d, want the cap 480", got.MinutesLeft(clk.now))
	}
	_ = w.Add("/p", "Bash", "ls", 5)
	if list := w.List(); len(list) != 1 || list[0].MinutesLeft(clk.now) != 5 {
		t.Errorf("not replaced: %+v", list)
	}
}

func TestRevoke(t *testing.T) {
	w, _, _ := newWindows(t)
	_ = w.Add("/p", "Bash", "ls", 5)
	_ = w.AddProject("/p", 5)
	id := w.List()[0].ID
	if ok, err := w.Revoke(id); !ok || err != nil {
		t.Fatalf("revoke = %v %v", ok, err)
	}
	if ok, _ := w.Revoke("deadbeef"); ok {
		t.Error("revoked a window that is not there")
	}
	if n, _ := w.RevokeAll(); n != 1 {
		t.Errorf("RevokeAll = %d", n)
	}
}

func TestUnsafeOrTamperedStateIsIgnoredWithAWarning(t *testing.T) {
	w, _, warns := newWindows(t)
	_ = w.Add("/p", "Bash", "ls", 5)
	if err := os.Chmod(w.Path(), 0o644); err != nil {
		t.Fatal(err)
	}
	if len(w.List()) != 0 || len(*warns) == 0 {
		t.Errorf("wide permissions accepted, warns=%v", *warns)
	}
	_ = os.Chmod(w.Path(), 0o600)
	bad := []string{
		`{"version":2,"windows":[{"id":"zz","project":"/p","tool":"a","shape":"b","created":1,"expires":9999}]}`,
		`{"version":3,"windows":[]}`,
		`{"version":1,"windows":[{"id":"abcdef01","project":"/p","tool":"*","shape":"*","created":1,"expires":9999,"kind":"project"}]}`,
		`{"version":2,"windows":[{"id":"abcdef01","project":"/p","tool":"a","shape":"b","created":1,"expires":9999,"kind":"project"}]}`,
		`{"version":2,"windows":[],"extra":1}`,
		`not json`,
	}
	for _, content := range bad {
		if err := os.WriteFile(w.Path(), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		if len(w.List()) != 0 {
			t.Errorf("accepted %s", content)
		}
	}
	target := filepath.Join(t.TempDir(), "elsewhere.json")
	_ = os.WriteFile(target, []byte(`{"version":2,"windows":[]}`), 0o600)
	_ = os.Remove(w.Path())
	if err := os.Symlink(target, w.Path()); err != nil {
		t.Fatal(err)
	}
	before := len(*warns)
	if len(w.List()) != 0 || len(*warns) == before {
		t.Error("a symlink was followed")
	}
}

func TestVersionOneFilesStillLoad(t *testing.T) {
	w, _, _ := newWindows(t)
	_ = EnsureDir(w.dir)
	content := `{"version":1,"windows":[{"id":"abcdef01","project":"/p","tool":"Bash","shape":"ls","created":900,"expires":5000}]}`
	_ = os.WriteFile(w.Path(), []byte(content), 0o600)
	if _, ok := w.Find("/p", "Bash", "ls"); !ok {
		t.Error("version 1 shape window did not load")
	}
}

func TestWindowsFarInTheFutureAreDropped(t *testing.T) {
	w, _, _ := newWindows(t)
	_ = EnsureDir(w.dir)
	content := `{"version":2,"windows":[{"id":"abcdef01","project":"/p","tool":"Bash","shape":"ls","created":900,"expires":99999999}]}`
	_ = os.WriteFile(w.Path(), []byte(content), 0o600)
	if len(w.List()) != 0 {
		t.Error("a window beyond the maximum was kept")
	}
}

func TestEventsRecordPruneAndSummary(t *testing.T) {
	dir := t.TempDir()
	clk := &clockBox{now: 2000000}
	ev := NewEvents(dir, clk.read)
	if _, age := ev.Summary(); age != -1 {
		t.Error("summary of nothing")
	}
	ts, err := ev.Record("session-1")
	if err != nil || ts != clk.now {
		t.Fatalf("record = %v %v", ts, err)
	}
	if strings.Contains(filepath.Base(ev.PathFor("session-1")), "session") {
		t.Error("the session text is in the file name")
	}
	info, err := os.Stat(ev.PathFor("session-1"))
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("event file: %v %v", info, err)
	}
	old := ev.PathFor("old")
	_ = WriteJSON(ev.dir, filepath.Base(old), map[string]any{"ts": 1})
	past := clk.now - 3*86400
	_ = os.Chtimes(old, timeOf(past), timeOf(past))
	ev.Prune()
	if _, err := os.Stat(old); err == nil {
		t.Error("an old event file survived")
	}
	if count, _ := ev.Summary(); count != 1 {
		t.Errorf("count = %d", count)
	}
}

func TestSessionFromJSON(t *testing.T) {
	if SessionFromJSON([]byte(`{"session_id":"abc","x":1}`)) != "abc" || SessionFromJSON([]byte(`{}`)) != "" || SessionFromJSON([]byte(`[`)) != "" {
		t.Error("SessionFromJSON")
	}
}

func TestRunLogHoldsOnlyKnownFields(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "s")
	idx := 1
	if err := WriteRun(dir, 0, Run{Reason: "answered", ButtonIndex: &idx, ElapsedMS: 5}); err != nil {
		t.Fatal(err)
	}
	rec, ok := ReadRun(dir)
	if !ok || rec["reason"] != "answered" || rec["timestamp"] != "1970-01-01T00:00:00+00:00" {
		t.Errorf("record = %v", rec)
	}
	if info, _ := os.Stat(dir); info.Mode().Perm() != 0o700 {
		t.Errorf("directory mode %v", info.Mode().Perm())
	}
}

func timeOf(sec float64) time.Time { return time.Unix(int64(sec), 0) }
