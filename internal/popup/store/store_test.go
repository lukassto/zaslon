//go:build !windows

// The popup runs on macOS. Its runtime tests need a POSIX host (/bin/sh, flock,
// executable scripts); on Windows the popup refuses to run, see store/sys_other.go.

package store

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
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
	if got, ok := w.FindProject("/p", "/home/u"); !ok || got.MinutesLeft(clk.now) != 30 {
		t.Errorf("project window = %+v %v", got, ok)
	}
	if len(w.ForProject("/p")) != 2 {
		t.Error("ForProject")
	}
	clk.now += 31 * 60
	if _, ok := w.FindProject("/p", "/home/u"); ok {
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
	if err := WriteRun(dir, 0, Run{Reason: "answered", ButtonIndex: &idx, ElapsedMS: 5}, 20); err != nil {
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

func TestSlotsAreExclusiveReleasedAndGoStale(t *testing.T) {
	dir := t.TempDir()
	clk := &clockBox{now: float64(time.Now().Unix())}
	s := NewSlots(dir, clk.read, 2, 600)
	first, p0, err := s.Claim()
	second, p1, err2 := s.Claim()
	if err != nil || err2 != nil || first != 0 || second != 1 || p0 == p1 {
		t.Fatalf("claims: %d %q %d %q %v %v", first, p0, second, p1, err, err2)
	}
	if slot, path, _ := s.Claim(); path != "" || slot < 0 || slot > 1 {
		t.Errorf("a crowd got slot %d with file %q", slot, path)
	}
	Release(p0)
	Release(p0)
	Release("")
	if slot, _, _ := s.Claim(); slot != 0 {
		t.Errorf("a released position was not reused: %d", slot)
	}
	// A window that never gave its position back frees it after the stale time.
	Release(p1)
	_, stale, _ := s.Claim()
	old := clk.now - 601
	_ = os.Chtimes(stale, timeOf(old), timeOf(old))
	if slot, _, _ := s.Claim(); slot != 1 {
		t.Errorf("claimed %d", slot)
	}
}

// A shutdown without a battery leaves slot files, and the clock may come back set
// earlier than they are. Such a file is a leftover, not a live position.
func TestSlotsFromBeforeAClockStepBackAreTakenOver(t *testing.T) {
	dir := t.TempDir()
	clk := &clockBox{now: float64(time.Now().Unix())}
	s := NewSlots(dir, clk.read, 1, 600)
	_, path, err := s.Claim()
	if err != nil || path == "" {
		t.Fatalf("claim: %q %v", path, err)
	}
	if slot, got, _ := s.Claim(); got != "" || slot != 0 {
		t.Fatalf("a live position was taken over: %d %q", slot, got)
	}
	clk.now -= 3600 // the clock came back an hour earlier
	if slot, got, _ := s.Claim(); got != path || slot != 0 {
		t.Errorf("a slot file from the future blocked the position: %d %q", slot, got)
	}
}

func TestSlotsAreNeverSharedByConcurrentClaims(t *testing.T) {
	dir := t.TempDir()
	clk := &clockBox{now: float64(time.Now().Unix())}
	s := NewSlots(dir, clk.read, 20, 600)
	got := make(chan int, 20)
	var wg sync.WaitGroup
	for range 20 {
		wg.Add(1)
		go func() { defer wg.Done(); slot, _, _ := s.Claim(); got <- slot }()
	}
	wg.Wait()
	close(got)
	seen := map[int]bool{}
	for slot := range got {
		if seen[slot] {
			t.Fatalf("slot %d was handed out twice", slot)
		}
		seen[slot] = true
	}
}

func TestRunHistoryKeepsTheNewestAndIgnoresBrokenLines(t *testing.T) {
	dir := t.TempDir()
	for i := range 5 {
		if err := WriteRun(dir, float64(i), Run{Reason: "answered", ElapsedMS: i}, 3); err != nil {
			t.Fatal(err)
		}
	}
	runs := ReadRuns(dir, 10)
	if len(runs) != 3 || runs[0]["elapsed_ms"] != 4.0 || runs[2]["elapsed_ms"] != 2.0 {
		t.Fatalf("history: %v", runs)
	}
	if rec, _ := ReadRun(dir); rec["elapsed_ms"] != 4.0 {
		t.Errorf("last-run.json is not the newest: %v", rec)
	}
	f, _ := os.OpenFile(filepath.Join(dir, HistoryFile), os.O_APPEND|os.O_WRONLY, 0o600)
	_, _ = f.WriteString("not json\n")
	_ = f.Close()
	if err := WriteRun(dir, 9, Run{Reason: "timeout", ElapsedMS: 9}, 3); err != nil {
		t.Fatal(err)
	}
	if runs := ReadRuns(dir, 2); len(runs) != 2 || runs[0]["elapsed_ms"] != 9.0 {
		t.Errorf("after a broken line: %v", runs)
	}
	if info, _ := os.Stat(filepath.Join(dir, HistoryFile)); info.Mode().Perm() != 0o600 {
		t.Errorf("history mode %v", info.Mode().Perm())
	}
}

func TestCallKey(t *testing.T) {
	in := map[string]any{"command": "ls", "n": 1.0}
	if CallKey("s", "toolu_1", "Bash", in) != "id:toolu_1" {
		t.Error("the tool_use_id is the key")
	}
	a, b := CallKey("s", "", "Bash", in), CallKey("s", "", "Bash", map[string]any{"n": 1.0, "command": "ls"})
	if a == "" || a != b || a == CallKey("s2", "", "Bash", in) || a == CallKey("s", "", "Bash", map[string]any{"command": "pwd"}) {
		t.Errorf("hash keys: %q %q", a, b)
	}
	if CallKey("s", "", "", nil) != "" || CallFromJSON([]byte(`{"session_id":"s"}`)) != "" || CallFromJSON([]byte("junk")) != "" {
		t.Error("an event without a tool is a session event")
	}
	if CallFromJSON([]byte(`{"session_id":"s","tool_use_id":"toolu_1"}`)) != "id:toolu_1" {
		t.Error("a PostToolUse payload names its call")
	}
}

func TestProjectWindowCoversNestedFolders(t *testing.T) {
	w, _, _ := newWindows(t)
	const home = "/home/u"
	for _, dir := range []string{"/home/u/work/morozlabs", home, "/"} {
		if err := w.AddProject(dir, 30); err != nil {
			t.Fatal(err)
		}
	}
	for project, want := range map[string]string{
		"/home/u/work/morozlabs":                      "/home/u/work/morozlabs",
		"/home/u/work/morozlabs/infrastructure/hosts": "/home/u/work/morozlabs", // a nested repository
		"/home/u/work/morozlabs-evil":                 "",                       // a sibling with the same prefix
		"/home/u/work/other":                          "",                       // home covers nothing below it
		"/srv/app":                                    "",                       // neither does the root
		home:                                          home,                     // only itself
	} {
		got, ok := w.FindProject(project, home)
		if (want == "") == ok || (ok && got.Project != want) {
			t.Errorf("FindProject(%q) = %q %v, want %q", project, got.Project, ok, want)
		}
	}
}

// A holder that is alive but stuck must not block a write for ever: the write
// fails after the wait, so the hook still reports its answer.
func TestStateLockWaitIsBounded(t *testing.T) {
	dir := t.TempDir()
	holder, err := os.OpenFile(filepath.Join(dir, lockFile), os.O_CREATE|os.O_RDWR, FileMode)
	if err != nil {
		t.Fatal(err)
	}
	defer holder.Close()
	if err := lockExclusive(holder, time.Second); err != nil {
		t.Fatal(err)
	}
	w := Windows{dir: dir, clock: func() float64 { return 1 }, maxSecs: 60, lockWait: 80 * time.Millisecond}
	start := time.Now()
	err = w.AddProject("/p", 5)
	if !errors.Is(err, ErrLockBusy) || time.Since(start) > 2*time.Second {
		t.Errorf("err = %v after %v", err, time.Since(start))
	}
	_ = holder.Close() // the holder ends: the lock is free again
	if err := w.AddProject("/p", 5); err != nil {
		t.Errorf("after the holder ended: %v", err)
	}
}
