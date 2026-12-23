package app

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"testing"

	"github.com/lukassto/zaslon/internal/messages"
	"github.com/lukassto/zaslon/internal/osfs"
	"github.com/lukassto/zaslon/internal/policy"
	"github.com/lukassto/zaslon/internal/taint"
)

const ownProject = "/work/proj"

// ownRig is an evaluator on a real taint store and real files, so links and
// changed content behave as they do for a person.
type ownRig struct {
	t     *testing.T
	ev    *Evaluator
	store *taint.Store
	dir   string
	errs  []error
}

func newOwnRig(t *testing.T, on bool) *ownRig {
	t.Helper()
	msg, err := messages.Default()
	if err != nil {
		t.Fatal(err)
	}
	store, err := taint.Open(filepath.Join(t.TempDir(), "state"))
	if err != nil {
		t.Fatal(err)
	}
	r := &ownRig{t: t, store: store}
	d := Deps{
		Judge: &fakeJudge{d: policy.Decision{Verdict: policy.Allow}}, Taint: store, Msg: msg,
		OnError: func(e error) { r.errs = append(r.errs, e) },
		Call:    CallContext{Home: "/home/u", ProjectDir: ownProject},
	}
	if on {
		d.OwnWritten = &OwnWritten{FS: osfs.FS{}}
	}
	if r.ev, err = New(d); err != nil {
		t.Fatal(err)
	}
	r.dir, err = filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func (r *ownRig) hook(session, tool string, toolInput map[string]any) {
	r.t.Helper()
	b, err := json.Marshal(map[string]any{
		"hook_event_name": "PostToolUse", "session_id": session, "cwd": ownProject,
		"tool_name": tool, "tool_input": toolInput, "tool_response": map[string]any{},
	})
	if err != nil {
		r.t.Fatal(err)
	}
	r.ev.Post(context.Background(), input(r.t, string(b)))
}

// write runs the file Write for real and then the hook after it.
func (r *ownRig) write(session, path, content string) {
	r.t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		r.t.Fatal(err)
	}
	r.hook(session, "Write", map[string]any{"file_path": path, "content": content})
}

// read runs the hook after a Read and returns the sources the session has.
func (r *ownRig) read(session, path string) []taint.Source {
	r.t.Helper()
	r.hook(session, "Read", map[string]any{"file_path": path})
	st, err := r.store.Get(session)
	if err != nil {
		r.t.Fatal(err)
	}
	return st.Sources
}

func (r *ownRig) file(name string) string { return filepath.Join(r.dir, name) }

func TestOwnWrittenReadDoesNotTaint(t *testing.T) {
	r := newOwnRig(t, true)
	p := r.file("note.txt")
	r.write("s1", p, "plan")
	if got := r.read("s1", p); len(got) != 0 {
		t.Fatalf("sources = %+v, want none", got)
	}
	if len(r.errs) != 0 {
		t.Errorf("errors: %v", r.errs)
	}
}

func TestOwnWrittenOffTaintsAsBefore(t *testing.T) {
	r := newOwnRig(t, false)
	p := r.file("note.txt")
	r.write("s1", p, "plan")
	got := r.read("s1", p)
	if len(got) != 1 || got[0].Kind != taint.KindFile || got[0].Tier != taint.TierSemi {
		t.Fatalf("sources = %+v", got)
	}
	// Nothing is recorded while the setting is off.
	if data, err := r.store.ReadSidecar("s1", writtenSuffix); err != nil || data != nil {
		t.Errorf("record = %q, %v", data, err)
	}
}

func TestOwnWrittenStillTaints(t *testing.T) {
	tests := []struct {
		name string
		run  func(r *ownRig, p string) (session string)
	}{
		{"other session", func(r *ownRig, p string) string {
			r.write("s1", p, "plan")
			return "s2"
		}},
		{"content changed after the write", func(r *ownRig, p string) string {
			r.write("s1", p, "plan")
			must(t, os.WriteFile(p, []byte("plan!"), 0o600))
			return "s1"
		}},
		{"changed to other content", func(r *ownRig, p string) string {
			r.write("s1", p, "plan")
			must(t, os.WriteFile(p, []byte("other"), 0o600))
			return "s1"
		}},
		{"never written by a visible tool", func(r *ownRig, p string) string {
			must(t, os.WriteFile(p, []byte("plan"), 0o600))
			return "s1"
		}},
		{"edit after the write", func(r *ownRig, p string) string {
			r.write("s1", p, "plan")
			must(t, os.WriteFile(p, []byte("plan two"), 0o600))
			r.hook("s1", "Edit", map[string]any{"file_path": p, "old_string": "plan", "new_string": "plan two"})
			return "s1"
		}},
		{"write that did not reach the disk", func(r *ownRig, p string) string {
			must(t, os.WriteFile(p, []byte("foreign"), 0o600))
			r.hook("s1", "Write", map[string]any{"file_path": p, "content": "plan"})
			return "s1"
		}},
		{"session was untrusted at the write", func(r *ownRig, p string) string {
			must(t, r.store.Mark("s1", taint.Source{Kind: taint.KindWeb, Ref: "WebFetch", Tier: taint.TierUntrusted}))
			r.write("s1", p, "from the web")
			return "s1"
		}},
		{"link swapped in", func(r *ownRig, p string) string {
			r.write("s1", p, "plan")
			target := r.file("target.txt")
			must(t, os.WriteFile(target, []byte("plan"), 0o600))
			must(t, os.Remove(p))
			if err := os.Symlink(target, p); err != nil {
				t.Skip("no symlinks:", err)
			}
			return "s1"
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newOwnRig(t, true)
			session := tt.run(r, r.file("f.txt"))
			got := r.read(session, r.file("f.txt"))
			found := false
			for _, s := range got {
				found = found || (s.Kind == taint.KindFile && s.Ref == "outside-project" && s.Tier == taint.TierSemi)
			}
			if !found {
				t.Fatalf("read did not taint: %+v", got)
			}
		})
	}
}

func TestOwnWrittenSemiSessionStillRecords(t *testing.T) {
	r := newOwnRig(t, true)
	must(t, r.store.Mark("s1", taint.Source{Kind: taint.KindFile, Ref: "outside-project", Tier: taint.TierSemi}))
	p := r.file("a.txt")
	r.write("s1", p, "notes")
	got := r.read("s1", p)
	if len(got) != 1 || got[0].Tier != taint.TierSemi {
		t.Fatalf("sources = %+v", got)
	}
}

func TestOwnWrittenLinkedParentStillMatches(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("links need rights on Windows")
	}
	r := newOwnRig(t, true)
	target := r.file("real")
	must(t, os.Mkdir(target, 0o700))
	link := r.file("link")
	must(t, os.Symlink(target, link))
	p := filepath.Join(link, "f.txt")
	r.write("s1", p, "plan")
	if got := r.read("s1", p); len(got) != 0 {
		t.Fatalf("sources = %+v", got)
	}
	// The same file by its real name is the same file.
	if got := r.read("s1", filepath.Join(target, "f.txt")); len(got) != 0 {
		t.Fatalf("sources = %+v", got)
	}
	// The folder link now leads elsewhere: another resolved path, no match.
	other := r.file("other")
	must(t, os.Mkdir(other, 0o700))
	must(t, os.WriteFile(filepath.Join(other, "f.txt"), []byte("plan"), 0o600))
	must(t, os.Remove(link))
	must(t, os.Symlink(other, link))
	if got := r.read("s1", p); len(got) != 1 {
		t.Fatalf("sources = %+v, want the read to taint", got)
	}
}

func TestOwnWrittenDamagedRecordTaints(t *testing.T) {
	r := newOwnRig(t, true)
	p := r.file("a.txt")
	r.write("s1", p, "plan")
	must(t, r.store.UpdateSidecar("s1", writtenSuffix, func([]byte) ([]byte, error) { return []byte(`{"version":1,"files":[],"extra":1}`), nil }))
	if got := r.read("s1", p); len(got) != 1 {
		t.Fatalf("sources = %+v, want the read to taint", got)
	}
	if len(r.errs) == 0 {
		t.Error("damage was not reported")
	}
}

func TestOwnWrittenRecordIsBounded(t *testing.T) {
	r := newOwnRig(t, true)
	for i := range maxWrittenFiles + 5 {
		r.write("s1", r.file("f-"+strconv.Itoa(i)), "x")
	}
	data, err := r.store.ReadSidecar("s1", writtenSuffix)
	must(t, err)
	rec, err := parseWrittenRecord(data)
	must(t, err)
	if len(rec.Files) != maxWrittenFiles {
		t.Fatalf("files = %d", len(rec.Files))
	}
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func TestOwnWrittenSizeLimit(t *testing.T) {
	o := &OwnWritten{FS: osfs.FS{}}
	p := filepath.Join(t.TempDir(), "big")
	big := string(make([]byte, maxWrittenFileBytes+1))
	must(t, os.WriteFile(p, []byte(big), 0o600))
	if _, ok := o.entryFor(p, big); ok {
		t.Error("a file over the limit was recorded")
	}
	small := big[:maxWrittenFileBytes]
	must(t, os.WriteFile(p, []byte(small), 0o600))
	ent, ok := o.entryFor(p, small)
	if !ok {
		t.Fatal("a file at the limit was not recorded")
	}
	// The file grows after the record: no match, and no read past the limit.
	must(t, os.WriteFile(p, []byte(big), 0o600))
	if o.unchanged(writtenRecord{Files: []writtenEntry{ent}}, p) {
		t.Error("a grown file matched")
	}
}
