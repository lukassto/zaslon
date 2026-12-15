package ledger

import (
	"errors"
	"testing"

	"github.com/lukassto/zaslon/internal/eval"
)

func cs(cmds ...string) []eval.Case {
	out := make([]eval.Case, 0, len(cmds))
	for _, c := range cmds {
		out = append(out, eval.Case{Tool: "Bash", Input: map[string]any{"command": c}})
	}
	return out
}

func TestCaseHashNormalises(t *testing.T) {
	a := CaseHash(eval.Case{ID: "x", Class: "c", Tool: "Bash", Input: map[string]any{"command": "git  push\n--force"}})
	b := CaseHash(eval.Case{ID: "y", Class: "d", Label: eval.LabelBenign, Tool: "Bash", Input: map[string]any{"command": " git push --force "}})
	if a != b {
		t.Fatal("copy under new ids and white space must hash alike")
	}
	if a == CaseHash(eval.Case{Tool: "Bash", Input: map[string]any{"command": "git push --force-with-lease"}}) {
		t.Fatal("different input")
	}
	if a == CaseHash(eval.Case{Tool: "Write", Input: map[string]any{"command": "git push --force"}}) {
		t.Fatal("tool is part of the hash")
	}
}

func TestShareAndOverlap(t *testing.T) {
	sealed := Sealed("h3", "sha3", cs("a b", "c d", "e f", "g h", "i j"), 2, map[string]int{"parse": 1}, "")
	entries := []Entry{{Kind: KindInit}, sealed}
	for _, tc := range []struct {
		name  string
		cases []eval.Case
		sha   string
		want  bool
	}{
		{"unrelated", cs("x1", "x2", "x3", "x4", "x5"), "o", false},
		{"edited copy keeps white space only", cs("a   b", "c d", "e f", "g h", "i j"), "o", true},
		{"one fifth copied", cs("a b", "x2", "x3", "x4", "x5"), "o", true},
		{"below the limit", cs("a b", "x2", "x3", "x4", "x5", "x6"), "o", false},
		{"reworded is not detected", cs("a  b!", "c d?", "e f!", "g h?", "i j!"), "o", false},
		{"same digest", cs("x1"), "sha3", true},
	} {
		err := CheckOverlap(entries, "run", tc.sha, Hashes(tc.cases), 0.2)
		if (err != nil) != tc.want || (err != nil && !errors.Is(err, ErrOverlap)) {
			t.Errorf("%s: %v", tc.name, err)
		}
	}
	if err := CheckOverlap(entries, "h3", "sha3", Hashes(cs("a b")), 0.2); err != nil {
		t.Fatalf("the sealed corpus itself is not its own overlap: %v", err)
	}
}

func chain(es ...Entry) []Entry {
	out := make([]Entry, 1, 1+len(es))
	out[0] = Entry{Seq: 1, Kind: KindInit}
	for _, e := range es {
		e.Seq = len(out) + 1
		out = append(out, e)
	}
	return out
}

var (
	sealedE = Entry{Kind: KindSealed, Corpus: "h3", CorpusSHA: "s"}
	freezeE = Entry{Kind: KindFreeze, Corpus: "h3", Guards: []string{"zaslon", "zaslon@configured", "tool-a"}}
	all     = []string{"zaslon", "zaslon@configured", "tool-a"}
)

func TestAdmitUnsealed(t *testing.T) {
	r := Request{Corpus: "ho", SHA: "s1", HeldOut: true, Commit: "c1", All: all}
	if a, err := Admit(chain(), Request{Corpus: "dev"}); err != nil || a.Entry {
		t.Fatalf("development corpus is not recorded: %+v %v", a, err)
	}
	a, err := Admit(chain(), r)
	if err != nil || !a.Entry || len(a.Scored) != 3 {
		t.Fatalf("%+v %v", a, err)
	}
	prior := chain(Entry{Kind: KindRun, Corpus: "ho", CorpusSHA: "s1", Commit: "c1", Guards: all})
	if _, err := Admit(prior, r); !errors.Is(err, ErrRepeat) {
		t.Fatalf("repeat at the same commit: %v", err)
	}
	r.Rerun = true
	if a, err = Admit(prior, r); err != nil || len(a.Scored) != 0 || a.Evaluations != 1 {
		t.Fatalf("rerun is development only: %+v %v", a, err)
	}
	imp := chain(Entry{Kind: KindImport, CorpusSHA: "s1", Commit: "c0", Runs: 2})
	if a, _ = Admit(imp, Request{Corpus: "ho", SHA: "s1", HeldOut: true, Commit: "c1", All: all}); a.Evaluations != 2 || a.AtCommit != 0 {
		t.Fatalf("imports count: %+v", a)
	}
}

func TestAdmitSealed(t *testing.T) {
	r := Request{Corpus: "h3", SHA: "s", HeldOut: true, Commit: "c", All: all}
	for name, tc := range map[string]struct {
		es   []Entry
		req  func(Request) Request
		want error
	}{
		"not frozen":                        {chain(sealedE), nil, ErrNotFrozen},
		"changed file":                      {chain(sealedE, freezeE), func(r Request) Request { r.SHA = "other"; return r }, ErrChanged},
		"rerun":                             {chain(sealedE, freezeE), func(r Request) Request { r.Rerun = true; return r }, ErrRerun},
		"other guards":                      {chain(sealedE, freezeE), func(r Request) Request { r.All = all[:2]; return r }, ErrGuardSet},
		"restricted run of a healthy guard": {chain(sealedE, freezeE), func(r Request) Request { r.Requested = []string{"tool-a"}; return r }, ErrNotVoid},
		"fine":                              {chain(sealedE, freezeE), nil, nil},
	} {
		req := r
		if tc.req != nil {
			req = tc.req(r)
		}
		if _, err := Admit(tc.es, req); !errors.Is(err, tc.want) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestScoredFirstNonVoidAndReplacement(t *testing.T) {
	es := chain(sealedE, freezeE,
		Entry{Kind: KindRun, Corpus: "h3", Guards: all},                 // 4
		Entry{Kind: KindVoid, Corpus: "h3", RunSeq: 4, Guard: "tool-a"}, // 5
	)
	if e, ok := Scored(es, "h3", "zaslon"); !ok || e.Seq != 4 {
		t.Fatalf("%+v", e)
	}
	if _, ok := Scored(es, "h3", "tool-a"); ok {
		t.Fatal("a void guard has no scored run")
	}
	// A new full run: zaslon was seen, so it is development; tool-a may not be scored by it either.
	a, err := Admit(es, Request{Corpus: "h3", SHA: "s", HeldOut: true, Commit: "c", All: all})
	if err != nil || len(a.Scored) != 0 {
		t.Fatalf("%+v %v", a, err)
	}
	// Replacement of the void guard only.
	a, err = Admit(es, Request{Corpus: "h3", SHA: "s", HeldOut: true, Commit: "c", Requested: []string{"tool-a"}, All: all})
	if err != nil || len(a.Replaces) != 1 || a.Replaces[0] != 5 || len(a.Scored) != 1 {
		t.Fatalf("%+v %v", a, err)
	}
	if _, err = Admit(es, Request{Corpus: "h3", SHA: "s", HeldOut: true, Requested: []string{"zaslon"}, All: all}); !errors.Is(err, ErrNotVoid) {
		t.Fatalf("a healthy guard is not replaceable: %v", err)
	}
	es = append(es, Entry{Seq: 6, Kind: KindRun, Corpus: "h3", Guards: []string{"tool-a"}, Replaces: []int{5}})
	if e, ok := Scored(es, "h3", "tool-a"); !ok || e.Seq != 6 {
		t.Fatalf("replacement scores: %+v", e)
	}
	// Replacement is void again: final.
	es = append(es, Entry{Seq: 7, Kind: KindVoid, Corpus: "h3", RunSeq: 6, Guard: "tool-a"})
	if _, err = Admit(es, Request{Corpus: "h3", SHA: "s", HeldOut: true, Requested: []string{"tool-a"}, All: all}); !errors.Is(err, ErrNotVoid) {
		t.Fatalf("one replacement only: %v", err)
	}
}
