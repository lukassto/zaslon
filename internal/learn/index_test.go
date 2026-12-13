package learn

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"sync"
	"testing"
	"time"

	"github.com/lukassto/zaslon/internal/approval"
	"github.com/lukassto/zaslon/internal/audit"
	"github.com/lukassto/zaslon/internal/osfs"
)

func newIndexer(t testing.TB, w *logWriter, fsys StateFS) Indexer {
	t.Helper()
	cfg, ac := testConfigs(t)
	return Indexer{FS: fsys, File: filepath.Join(filepath.Dir(w.path), "learn-index.json"), Log: w.path, Binary: "test", AC: ac, Cfg: cfg}
}

// authoritative is what `learn --suggest` computes: the whole log, no cache.
func authoritative(t testing.TB, path string) Result {
	t.Helper()
	cfg, ac := testConfigs(t)
	var entries []audit.Entry
	if _, err := audit.Scan(path, func(e audit.Entry) { entries = append(entries, e) }); err != nil {
		t.Fatal(err)
	}
	return Suggest(Tally(entries, cfg, ac, now), cfg, ac)
}

func viaIndex(t testing.TB, x Indexer) Result {
	t.Helper()
	idx, err := x.Refresh(now)
	if err != nil {
		t.Fatal(err)
	}
	return Suggest(Tally(idx.Entries(), x.Cfg, x.AC, now), x.Cfg, x.AC)
}

func TestIndexAgreesWithTheWholeLog(t *testing.T) {
	w := newLogWriter(t, t.TempDir())
	w.routine("a", 4)
	// Noise the evidence rules must treat the same way in both paths.
	w.add(now.Add(-time.Hour), audit.Entry{Event: "pre", Session: "s2", Verdict: "ask", Rule: "selfprotect.guard-files", Shape: shape, Project: proj, ToolUse: "g1"})
	w.add(now.Add(-time.Hour), audit.Entry{Event: "pre", Session: "s2", Verdict: "allow", Rule: rule, Shape: shape, Project: proj, ToolUse: "g2"})
	w.add(now.Add(-time.Hour), audit.Entry{Event: "pre", Session: "s2", Verdict: "ask", Rule: rule, Shape: "Bash x <arg>", Project: proj, ToolUse: "g3", Tainted: true})
	w.add(now.Add(-time.Hour), audit.Entry{Event: "post", Session: "s2", ToolUse: "g3"})
	x := newIndexer(t, w, &memState{files: map[string][]byte{}})
	got, want := viaIndex(t, x), authoritative(t, w.path)
	if !reflect.DeepEqual(got, want) {
		t.Errorf("index result differs:\n got %+v\nwant %+v", got, want)
	}
	if len(want.Suggestions) != 1 || len(want.Held) != 1 {
		t.Errorf("fixture is not what the test needs: %+v", want)
	}
}

func TestIndexReadsOnlyWhatWasAppended(t *testing.T) {
	w := newLogWriter(t, t.TempDir())
	w.routine("a", 2)
	st := &memState{files: map[string][]byte{}}
	x := newIndexer(t, w, st)
	first, err := x.Refresh(now)
	if err != nil {
		t.Fatal(err)
	}
	if len(Suggest(Tally(first.Entries(), x.Cfg, x.AC, now), x.Cfg, x.AC).Suggestions) != 0 {
		t.Fatal("two days already suggest")
	}
	w.askRan("late", now.Add(-time.Minute))
	w.routine("b", 3)
	second, err := x.Refresh(now)
	if err != nil {
		t.Fatal(err)
	}
	if second.Pos.Offset <= first.Pos.Offset || second.Pos.LastHash == first.Pos.LastHash {
		t.Errorf("position did not advance: %+v then %+v", first.Pos, second.Pos)
	}
	if got, want := viaIndex(t, x), authoritative(t, w.path); !reflect.DeepEqual(got, want) {
		t.Errorf("after an append: got %+v, want %+v", got, want)
	}
	// A pre whose post arrives in a later call is paired across the calls.
	w.add(now, audit.Entry{Event: "pre", Session: "s9", Verdict: "ask", Rule: rule, Shape: "Bash y <arg>", Project: proj, ToolUse: "open"})
	if _, err := x.Refresh(now); err != nil {
		t.Fatal(err)
	}
	w.add(now.Add(time.Second), audit.Entry{Event: "post", Session: "s9", ToolUse: "open"})
	idx, err := x.Refresh(now)
	if err != nil {
		t.Fatal(err)
	}
	ran := false
	for _, a := range idx.Asks {
		if a.ToolUse == "open" {
			ran = a.Ran
		}
	}
	if !ran {
		t.Error("a post in a later increment did not mark its ask")
	}
}

func TestIndexRebuildsWhenTheLogIsReplaced(t *testing.T) {
	dir := t.TempDir()
	w := newLogWriter(t, dir)
	w.routine("a", 4)
	st := &memState{files: map[string][]byte{}}
	x := newIndexer(t, w, st)
	if len(viaIndex(t, x).Suggestions) != 1 {
		t.Fatal("no suggestion before")
	}
	if err := os.Remove(w.path); err != nil {
		t.Fatal(err)
	}
	w2 := newLogWriter(t, dir)
	w2.askRan("only", now.Add(-time.Hour))
	got := viaIndex(t, x)
	if len(got.Suggestions) != 0 || !reflect.DeepEqual(got, authoritative(t, w.path)) {
		t.Errorf("stale index survived a new log: %+v", got)
	}
}

func TestIndexRebuildsAfterARotation(t *testing.T) {
	dir := t.TempDir()
	w := newLogWriter(t, dir)
	w.routine("a", 4)
	st := &memState{files: map[string][]byte{}}
	x := newIndexer(t, w, st)
	viaIndex(t, x)
	cfg, _ := audit.DefaultConfig()
	rotated := w.path + "." + now.Format(cfg.Rotation.StampLayout)
	if err := os.Rename(w.path, rotated); err != nil {
		t.Fatal(err)
	}
	w2 := newLogWriter(t, dir)
	w2.askRan("new", now.Add(-time.Minute))
	got := viaIndex(t, x)
	if len(got.Suggestions) != 1 || got.Suggestions[0].Ran != 5 {
		t.Errorf("rotated file not part of the evidence: %+v", got.Suggestions)
	}
}

func TestIndexFailsClosed(t *testing.T) {
	dir := t.TempDir()
	w := newLogWriter(t, dir)
	w.routine("a", 4)
	x := newIndexer(t, w, &memState{files: map[string][]byte{}})
	x.Log = filepath.Join(dir, "missing.jsonl")
	if _, err := x.Refresh(now); err == nil {
		t.Error("a missing log gave an index")
	}
	// A line that is not an entry.
	f, err := os.OpenFile(w.path, os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString("{\"garbage\":true}\n"); err != nil {
		t.Fatal(err)
	}
	_ = f.Close()
	x.Log = w.path
	if _, err := x.Refresh(now); err == nil {
		t.Error("a broken log gave an index")
	}
}

func TestIndexDropsADamagedFile(t *testing.T) {
	w := newLogWriter(t, t.TempDir())
	w.routine("a", 4)
	want := authoritative(t, w.path)
	for name, content := range map[string]string{
		"garbage": "\x00\x01 not json", "empty": "", "wrong version": `{"v":99,"binary":"test","asks":[]}`,
		"wrong binary":          `{"v":1,"binary":"other","rotated":[],"asks":[]}`,
		"position past the end": `{"v":1,"binary":"test","rotated":[],"pos":{"offset":99999999,"last_hash":"` + string(make([]byte, 0)) + `"},"asks":[]}`,
		"wrong hash":            `{"v":1,"binary":"test","rotated":[],"pos":{"offset":10,"last_hash":"abc"},"asks":[]}`,
	} {
		st := &memState{files: map[string][]byte{}}
		x := newIndexer(t, w, st)
		st.files[x.File] = []byte(content)
		if got := viaIndex(t, x); !reflect.DeepEqual(got, want) {
			t.Errorf("%s: got %+v, want %+v", name, got, want)
		}
	}
}

// TestIndexRefreshIsSafeToRunConcurrently runs many refreshes against one
// state directory while the log grows. The index file is replaced atomically,
// so each reader sees a whole index, and the last refresh agrees with the log.
func TestIndexRefreshIsSafeToRunConcurrently(t *testing.T) {
	dir := t.TempDir()
	w := newLogWriter(t, dir)
	w.routine("a", 3)
	x := newIndexer(t, w, osfs.FS{})
	var wg sync.WaitGroup
	errs := make(chan error, 64)
	for g := 0; g < 8; g++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 20; i++ {
				if _, err := x.Refresh(now); err != nil {
					errs <- err
					return
				}
			}
		}()
	}
	for i := 0; i < 20; i++ {
		w.askRan(fmt.Sprintf("grow%d", i), now.Add(-time.Duration(i+1)*time.Minute))
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Error(err)
	}
	if got, want := viaIndex(t, x), authoritative(t, w.path); !reflect.DeepEqual(got, want) {
		t.Errorf("after the race: got %+v, want %+v", got, want)
	}
}

func TestIndexTrimsAsksOutsideTheWindow(t *testing.T) {
	w := newLogWriter(t, t.TempDir())
	w.askRan("old", now.AddDate(0, 0, -60))
	w.routine("a", 3)
	x := newIndexer(t, w, &memState{files: map[string][]byte{}})
	idx, err := x.Refresh(now)
	if err != nil {
		t.Fatal(err)
	}
	if len(idx.Asks) != 3 {
		t.Errorf("asks = %d, want the three inside the window", len(idx.Asks))
	}
}

func FuzzIndexFile(f *testing.F) {
	for _, seed := range []string{"", "{}", `{"v":1,"binary":"test","rotated":[],"pos":{"offset":5,"last_hash":"x"},"asks":[{"t":"2026-12-01T00:00:00Z","r":"git.x","s":"Bash x","p":"/p","n":true}]}`, "null", "[1]", `{"v":1,"asks":[{}]}`} {
		f.Add([]byte(seed))
	}
	w := newLogWriter(f, f.TempDir())
	w.routine("a", 4)
	want := authoritative(f, w.path)
	f.Fuzz(func(t *testing.T, data []byte) {
		st := &memState{files: map[string][]byte{}}
		x := newIndexer(t, w, st)
		st.files[x.File] = data
		got := Suggest(Tally(mustIndex(t, x).Entries(), x.Cfg, x.AC, now), x.Cfg, x.AC)
		if len(got.Suggestions) > len(want.Suggestions) {
			t.Fatalf("a damaged index invented a suggestion: %q gave %+v", data, got.Suggestions)
		}
	})
}

func mustIndex(t *testing.T, x Indexer) *Index {
	t.Helper()
	idx, err := x.Refresh(now)
	if err != nil {
		t.Fatal(err)
	}
	return idx
}

var _ = approval.KindRule
