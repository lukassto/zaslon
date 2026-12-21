package cli

import (
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/lukassto/zaslon/internal/doctor"
	"github.com/lukassto/zaslon/internal/messages"
	"github.com/lukassto/zaslon/internal/policy"
)

// doctorKeyUse is one place that makes the doctor emit a catalogue key.
type doctorKeyUse struct {
	where  string
	key    string
	needFx bool // the result is not OK, so the doctor prints the fix
}

// doctorKeyUses finds the keys the doctor can emit from literals: the calls of
// result with a literal key, and the keys of redirect-style helpers that pick
// the key in a variable (any "zaslon." literal that names a doctor result).
func doctorKeyUses(t *testing.T) []doctorKeyUse {
	t.Helper()
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	var uses []doctorKeyUse
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		fset := token.NewFileSet()
		file, err := parser.ParseFile(fset, f, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		direct := map[*ast.BasicLit]bool{}
		ast.Inspect(file, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok || sel.Sel.Name != "result" || len(call.Args) < 2 {
				return true
			}
			st, ok := call.Args[0].(*ast.SelectorExpr)
			if !ok {
				return true
			}
			lit, ok := call.Args[1].(*ast.BasicLit)
			if !ok || lit.Kind != token.STRING {
				return true
			}
			key, _ := strconv.Unquote(lit.Value)
			direct[lit] = true
			uses = append(uses, doctorKeyUse{fset.Position(lit.Pos()).String(), key, st.Sel.Name != "OK"})
			return true
		})
		ast.Inspect(file, func(n ast.Node) bool {
			lit, ok := n.(*ast.BasicLit)
			if !ok || lit.Kind != token.STRING || direct[lit] {
				return true
			}
			key, _ := strconv.Unquote(lit.Value)
			if strings.HasPrefix(key, "zaslon.") && strings.Count(key, ".") >= 2 && !strings.ContainsAny(key, " /") {
				uses = append(uses, doctorKeyUse{where: fset.Position(lit.Pos()).String(), key: key})
			}
			return true
		})
	}
	return uses
}

// Every key the doctor can emit has its text in the catalogue: a missing key
// shows up as "[missing message key]" in front of the person.
func TestDoctorMessageKeysExist(t *testing.T) {
	t.Parallel()
	cat, err := messages.Default()
	if err != nil {
		t.Fatal(err)
	}
	uses := doctorKeyUses(t)
	if len(uses) < 20 {
		t.Fatalf("found only %d doctor keys, the scan is broken", len(uses))
	}
	has := func(key string) bool { _, ok := cat.Template("doctor." + key); return ok }
	for _, u := range uses {
		switch {
		case u.needFx:
			if !has(u.key+".detail") || !has(u.key+".fix") {
				t.Errorf("%s: doctor.%s needs .detail and .fix", u.where, u.key)
			}
		case !has(u.key+".detail") && !has(u.key+".title") && !has(u.key):
			t.Errorf("%s: doctor.%s has no text", u.where, u.key)
		}
	}
}

// TestDoctorMessageIDsDecodeToTheTerminalReport: the plain command stays
// English sentences without a mark, and the report that the dashboard asks for
// (every check, host and Zaslon's own) decodes without a translation to exactly
// that report, titles, details and fixes included.
func TestDoctorMessageIDsDecodeToTheTerminalReport(t *testing.T) {
	t.Parallel()
	type entry struct{ ID, Title, Status, Detail, Fix string }
	h := newHarness(t) // one home, so both reports name the same paths
	read := func(args ...string) []entry {
		h.out.Reset()
		h.run(args...)
		var doc struct {
			Results []entry `json:"results"`
		}
		if err := json.Unmarshal(h.out.Bytes(), &doc); err != nil {
			t.Fatalf("%v: %s", err, h.out.String())
		}
		return doc.Results
	}
	plain := read("doctor", "--json")
	marked := read("doctor", "--json", "--message-ids")
	if len(plain) < 15 || len(plain) != len(marked) {
		t.Fatalf("%d checks, marked %d", len(plain), len(marked))
	}
	cat, err := messages.Default()
	if err != nil {
		t.Fatal(err)
	}
	lookup := func(id string) (string, bool) { return cat.Template(id) }
	for i, p := range plain {
		if strings.ContainsAny(p.Title+p.Detail+p.Fix, "\x02\x03") {
			t.Errorf("%s: the plain report carries marks", p.ID)
		}
		m := marked[i]
		for field, pair := range map[string][2]string{"title": {p.Title, m.Title}, "detail": {p.Detail, m.Detail}, "fix": {p.Fix, m.Fix}} {
			if got := doctor.Decode(pair[1], lookup); got != pair[0] {
				t.Errorf("%s %s:\n got %q\nwant %q", p.ID, field, got, pair[0])
			}
		}
		if p.Detail != "" && m.Detail == p.Detail {
			t.Errorf("%s: the detail is not marked", p.ID)
		}
	}
}

// TestDoctorChecksOfZaslonAreMarkedToo: the joined item sentences keep their
// own marks, so each item can be worded on its own.
func TestDoctorChecksOfZaslonAreMarkedToo(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.env.PolicyFiles = func(EngineInput) ([]policy.FileInfo, error) {
		return []policy.FileInfo{{Path: "/u/pol.d/a.yml", Authority: policy.AuthorityUser, Loaded: true, Rules: 3}}, nil
	}
	h.run("doctor", "--json", "--message-ids")
	out := h.out.String()
	for _, want := range []string{`\u0002doctor.zaslon.policy.files.item_loaded`, `\u0002doctor.zaslon.policy.files.pin_none`, `\u0002doctor.zaslon.policy.title`} {
		if !strings.Contains(out, want) {
			t.Errorf("no %s in the report:\n%s", want, out)
		}
	}
}
