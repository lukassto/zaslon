package approval

import (
	"encoding/json"
	"errors"
	"io/fs"
	"strings"
	"testing"
	"time"

	"github.com/lukassto/zaslon/internal/migrate"
)

const probPath = "/state/probation.jsonl"

// logMem adds appending to the in-memory file system. failAppend makes every
// append fail, to prove that a broken log never changes an answer.
type logMem struct {
	*memFS
	failAppend bool
}

func (m *logMem) AppendFile(name string, data []byte, _ fs.FileMode) error {
	if m.failAppend {
		return errors.New("disk full")
	}
	m.files[name] = append(m.files[name], data...)
	return nil
}

type probRig struct {
	p     *Probation
	store *Store
	mem   *logMem
	cfg   Config
	a     Approval
}

// newProbRig stores one typed approval for /work/proj and watches it.
func newProbRig(t *testing.T) *probRig {
	t.Helper()
	cfg := mustConfig(t)
	mem := &logMem{memFS: &memFS{files: map[string][]byte{}}}
	store := Open(mem, relPath, cfg)
	a, err := store.Add(NewApproval{
		Scope: Scope{Kind: KindRule, Value: "git.force-push"}, Shape: "Bash git push --force origin <arg>",
		Project: Project{Path: "/work/proj"}, TTL: 24 * time.Hour,
	}, t0)
	if err != nil {
		t.Fatal(err)
	}
	return &probRig{p: NewProbation(mem, probPath, cfg, store), store: store, mem: mem, cfg: cfg, a: a}
}

func okCall() Observation {
	return Observation{
		Verdict: "ask", Rule: "git.force-push", Shape: "Bash git push --force origin <arg>", Project: "/work/proj",
		Remote: "github.com/acme/proj", Cwd: "project", Session: "h1", Agent: "main",
	}
}

func (r *probRig) watch(t *testing.T, o Observation, at time.Time) Outcome {
	t.Helper()
	out, err := r.p.Watch(r.a, o, at)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestProbationQuietCallsRaiseNothing(t *testing.T) {
	r := newProbRig(t)
	for i := range 3 {
		out := r.watch(t, okCall(), t0.Add(time.Duration(i)*time.Minute))
		if !out.Lower || out.Signal != "" || len(out.Soft) != 0 {
			t.Fatalf("call %d: %+v", i, out)
		}
	}
	st, _ := r.p.Statuses([]Approval{r.a}, t0.Add(time.Hour))
	if s := st[r.a.ID]; s.State != StateWatching || s.Calls != 3 || s.Soft != 0 || s.Hard != 0 || s.Base["ask"] != 3 {
		t.Errorf("status = %+v", s)
	}
}

func TestProbationSignals(t *testing.T) {
	long := strings.Repeat("x", 230)
	tests := []struct {
		name   string
		mod    func(*Approval, *Observation) // applied to the second call; the first is okCall
		first  func(*Observation)
		signal string
		hard   bool
	}{
		{name: "outside project", mod: func(_ *Approval, o *Observation) { o.Project = "/other" }, signal: SignalOutsideProject, hard: true},
		{name: "new remote", mod: func(_ *Approval, o *Observation) { o.Remote = "github.com/acme/other" }, signal: SignalNewRemote, hard: true},
		{name: "remote appears", mod: func(_ *Approval, o *Observation) { o.Remote = "" }, signal: SignalNewRemote, hard: true},
		{name: "untrusted earlier", mod: func(_ *Approval, o *Observation) { o.Tainted = true }, signal: SignalEarlierUntrusted, hard: true},
		{name: "tight shape", mod: func(_ *Approval, o *Observation) { o.Shape = "Bash " + long }, signal: SignalTightShape},
		{name: "new host", first: func(o *Observation) { o.Host = "a.example" }, mod: func(_ *Approval, o *Observation) { o.Host = "b.example" }, signal: SignalNewHost},
		{name: "larger blast", mod: func(_ *Approval, o *Observation) { o.Blast = "git-rewrite" }, signal: SignalLargerBlast},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newProbRig(t)
			first := okCall()
			if tt.first != nil {
				tt.first(&first)
			}
			next := first
			tt.mod(&r.a, &next)
			if out := r.watch(t, first, t0); out.Signal != "" && tt.first != nil {
				t.Fatalf("first call: %+v", out)
			}
			out := r.watch(t, next, t0.Add(time.Minute))
			if tt.hard {
				if out.Lower || out.Signal != tt.signal {
					t.Fatalf("a hard signal must refuse the call: %+v", out)
				}
				return
			}
			if !out.Lower || len(out.Soft) != 1 || out.Soft[0] != tt.signal {
				t.Fatalf("a soft signal is only flagged: %+v", out)
			}
		})
	}
}

// releaseApproval returns a directory release that replaces the typed approval of a test.
func releaseApproval(a *Approval, r Release) Approval {
	return Approval{ID: a.ID, Kind: KindRelease, Release: &r, Created: a.Created, Expires: a.Expires}
}

func TestProbationOtherAgentIsSoftForReleases(t *testing.T) {
	r := newProbRig(t)
	rel := releaseApproval(&r.a, Release{Dir: "/work/proj", Subagents: true})
	first, next := okCall(), okCall()
	next.Agent, next.AgentType = "sub", "researcher"
	if _, err := r.p.Watch(rel, first, t0); err != nil {
		t.Fatal(err)
	}
	out, err := r.p.Watch(rel, next, t0.Add(time.Minute))
	if err != nil || !out.Lower || len(out.Soft) != 1 || out.Soft[0] != SignalOtherAgent {
		t.Errorf("%+v %v", out, err)
	}
	if _, err := r.p.Watch(r.a, next, t0); err != nil {
		t.Fatal(err) // a typed approval has no such signal, see the classes in the data
	}
}

func TestProbationSignalsApplyOnlyToTheirClasses(t *testing.T) {
	r := newProbRig(t)
	rel := releaseApproval(&r.a, Release{Session: "h1"})
	first, next := okCall(), okCall()
	next.Project, next.Remote = "/other", "github.com/acme/other"
	out1, _ := r.p.Watch(rel, first, t0)
	out2, err := r.p.Watch(rel, next, t0.Add(time.Minute))
	if err != nil || !out1.Lower || !out2.Lower || out2.Signal != "" || len(out2.Soft) != 0 {
		t.Errorf("a session release spans projects by design: %+v %v", out2, err)
	}
}

func TestProbationSignalsHaveNoEffectWithoutEarlierCall(t *testing.T) {
	r := newProbRig(t)
	o := okCall()
	o.Blast, o.Host, o.Remote = "git-rewrite", "x.example", "other"
	if out := r.watch(t, o, t0); !out.Lower || len(out.Soft) != 0 {
		t.Errorf("nothing to compare the first call to: %+v", out)
	}
}

func TestProbationHardSignalSuspends(t *testing.T) {
	r := newProbRig(t)
	r.watch(t, okCall(), t0)
	bad := okCall()
	bad.Project = "/other"
	out := r.watch(t, bad, t0.Add(time.Minute))
	if out.Lower || out.Signal != SignalOutsideProject {
		t.Fatalf("%+v", out)
	}
	list, err := r.store.List()
	if err != nil || list[0].Suspended == nil || list[0].Suspended.Signal != SignalOutsideProject {
		t.Fatalf("approval not suspended: %+v %v", list, err)
	}
	// The next call is refused even when it looks fine.
	if out := r.watch(t, okCall(), t0.Add(2*time.Minute)); out.Lower || out.Signal != SignalOutsideProject {
		t.Errorf("a suspended approval lowers again: %+v", out)
	}
	// A suspended approval no longer matches, and is found as suspended.
	q := Query{Rule: "git.force-push", Shape: r.a.Shape, Project: "/work/proj", Now: t0.Add(time.Hour)}
	if _, ok := r.cfg.Match(list, q); ok {
		t.Error("a suspended approval still matches")
	}
	q.Suspended = true
	if m, ok := r.cfg.Match(list, q); !ok || m.ID != r.a.ID {
		t.Error("the suspended approval is not found for its reason")
	}
	st, _ := r.p.Statuses(list, t0.Add(time.Hour))
	if s := st[r.a.ID]; s.State != StateSuspended || s.Signal != SignalOutsideProject || s.Hard != 1 {
		t.Errorf("status = %+v", s)
	}
}

// A suspension that could not be written to the approvals file still holds, because
// the log says it too.
func TestProbationSuspensionHoldsFromTheLogAlone(t *testing.T) {
	r := newProbRig(t)
	delete(r.mem.files, relPath) // the approval is gone from the file: Suspend fails
	bad := okCall()
	bad.Tainted = true
	out, err := r.p.Watch(r.a, bad, t0)
	if err == nil || out.Lower {
		t.Fatalf("want a refused call and a reported error, got %+v %v", out, err)
	}
	if out, _ := r.p.Watch(r.a, okCall(), t0.Add(time.Minute)); out.Lower {
		t.Error("the log suspension was ignored")
	}
}

func TestProbationEndConditions(t *testing.T) {
	t.Run("calls", func(t *testing.T) {
		r := newProbRig(t)
		for i := range r.cfg.Probation.Calls {
			r.watch(t, okCall(), t0.Add(time.Duration(i)*time.Second))
		}
		st, _ := r.p.Statuses([]Approval{r.a}, t0.Add(time.Minute))
		if st[r.a.ID].State != StateConfirmed {
			t.Errorf("status = %+v", st[r.a.ID])
		}
		bad := okCall()
		bad.Project = "/other"
		if out := r.watch(t, bad, t0.Add(time.Hour)); !out.Lower {
			t.Error("a call after the probation was still judged")
		}
		if n := strings.Count(string(r.mem.files[probPath]), "\n"); n != r.cfg.Probation.Calls {
			t.Errorf("%d records, want %d: nothing is logged after the end", n, r.cfg.Probation.Calls)
		}
	})
	t.Run("days", func(t *testing.T) {
		r := newProbRig(t)
		r.a.Expires = t0.AddDate(0, 0, 30).Format(time.RFC3339)
		r.watch(t, okCall(), t0)
		end := t0.AddDate(0, 0, r.cfg.Probation.Days)
		list := []Approval{r.a}
		if st, _ := r.p.Statuses(list, end.Add(-time.Second)); st[r.a.ID].State != StateWatching {
			t.Errorf("one second before the end: %+v", st[r.a.ID])
		}
		if st, _ := r.p.Statuses(list, end); st[r.a.ID].State != StateConfirmed {
			t.Errorf("at the end: %+v", st[r.a.ID])
		}
	})
	t.Run("approval expiry comes first", func(t *testing.T) {
		r := newProbRig(t)
		r.a.Expires = t0.Add(time.Hour).Format(time.RFC3339)
		if st, _ := r.p.Statuses([]Approval{r.a}, t0.Add(time.Hour)); st[r.a.ID].State != StateConfirmed {
			t.Errorf("%+v", st[r.a.ID])
		}
	})
}

func TestProbationLogFailureNeverBlocksOrWidens(t *testing.T) {
	r := newProbRig(t)
	r.mem.failAppend = true
	out, err := r.p.Watch(r.a, okCall(), t0)
	if err == nil || !out.Lower || out.Signal != "" {
		t.Errorf("a quiet call with a broken log: %+v %v", out, err)
	}
	bad := okCall()
	bad.Tainted = true
	out, err = r.p.Watch(r.a, bad, t0)
	if err == nil || out.Lower {
		t.Errorf("a hard signal must still refuse when the log is broken: %+v %v", out, err)
	}
	list, _ := r.store.List()
	if list[0].Suspended == nil {
		t.Error("the approval was not suspended in its file")
	}
}

func TestProbationLogReading(t *testing.T) {
	r := newProbRig(t)
	r.mem.files[probPath] = []byte("not json\n" + `{"v":9,"kind":"suspend","approval":"` + r.a.ID + `","signal":"new_host"}` + "\n\n")
	if out := r.watch(t, okCall(), t0); !out.Lower {
		t.Errorf("a record of a newer version or a broken line suspended the approval: %+v", out)
	}
	r.mem.files[probPath] = []byte(strings.Repeat("x", r.cfg.Probation.MaxBytes+1))
	if out, err := r.p.Watch(r.a, okCall(), t0); err == nil || !out.Lower {
		t.Errorf("an oversized log is reported and the approval stays as made: %+v %v", out, err)
	}
}

func TestProbationCompactKeepsWhatItDoesNotKnow(t *testing.T) {
	r := newProbRig(t)
	r.watch(t, okCall(), t0)
	r.mem.files[probPath] = append(r.mem.files[probPath],
		[]byte(`{"v":1,"kind":"call","approval":"gone0000"}`+"\n"+`{"v":7,"kind":"call","approval":"gone0000"}`+"\n")...)
	if err := r.p.Compact([]Approval{r.a}); err != nil {
		t.Fatal(err)
	}
	got := string(r.mem.files[probPath])
	if strings.Contains(got, `"v":1,"kind":"call","approval":"gone0000"`) || !strings.Contains(got, r.a.ID) || !strings.Contains(got, `"v":7`) {
		t.Errorf("compacted log:\n%s", got)
	}
}

func TestSuspendedFileIsVersionThreeAndRefusedByOlderBinaries(t *testing.T) {
	r := newProbRig(t)
	if err := r.store.Suspend(r.a.ID, Suspension{At: "2026-12-01T12:00:00Z", Signal: SignalNewRemote}); err != nil {
		t.Fatal(err)
	}
	var f oldFile
	if err := json.Unmarshal(r.mem.files[relPath], &f); err != nil || f.Version != 3 {
		t.Fatalf("version %d, %v", f.Version, err)
	}
	var newer *migrate.NewerError
	if err := migrate.CheckKnown("approvals", relPath, f.Version, 2); !errors.As(err, &newer) {
		t.Errorf("a 0.2.0 binary without suspension accepts version %d", f.Version)
	}
	if err := r.store.Revoke(r.a.ID); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(r.mem.files[relPath], &f); err != nil || f.Version != 1 {
		t.Errorf("after revoking the file is version %d, %v", f.Version, err)
	}
	if err := r.store.Suspend("missing0", Suspension{}); !errors.Is(err, ErrNotFound) {
		t.Errorf("suspending an unknown id: %v", err)
	}
}

func TestOlderBinaryIgnoresTheProbationLog(t *testing.T) {
	// No code outside this package reads the file, and the approvals file
	// version above is what keeps an older binary from reading a suspended
	// approval. The log is a separate file name, never the approvals file.
	if c := mustConfig(t); c.Probation.FileName == c.FileName {
		t.Fatal("the probation log shares the approvals file")
	}
}

func TestProbationConfigIsValidated(t *testing.T) {
	good := string(configYAML)
	for name, edit := range map[string][2]string{
		"missing signal":    {"    tight_shape:        {severity: soft, classes: [typed, learned]}\n", ""},
		"bad severity":      {"severity: soft, classes: [typed, learned]}", "severity: loud, classes: [typed, learned]}"},
		"unknown class":     {"classes: [dir, session]}", "classes: [pod]}"},
		"zero days":         {"  days: 7", "  days: 0"},
		"percent too large": {"tight_shape_percent: 90", "tight_shape_percent: 101"},
		"path in file name": {"file_name: probation.jsonl", "file_name: a/b.jsonl"},
	} {
		t.Run(name, func(t *testing.T) {
			if !strings.Contains(good, edit[0]) {
				t.Fatalf("test edit %q not found", edit[0])
			}
			if _, err := ParseConfig([]byte(strings.Replace(good, edit[0], edit[1], 1))); err == nil {
				t.Error("an invalid probation config was accepted")
			}
		})
	}
}
