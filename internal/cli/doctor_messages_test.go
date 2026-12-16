package cli

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/lukassto/zaslon/internal/messages"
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

// TestDoctorMessageIDsFlagMarksHostTextsOnly: the plain command stays English
// sentences, the flag the dashboard sets gives the host checks as message ids
// and leaves the checks of Zaslon itself as sentences.
func TestDoctorMessageIDsFlagMarksHostTextsOnly(t *testing.T) {
	plain := newHarness(t)
	plain.run("doctor", "--json")
	if strings.ContainsAny(plain.out.String(), "\x02\x03") || strings.Contains(plain.out.String(), `\u0002`) {
		t.Fatalf("the plain report carries marks: %s", plain.out.String())
	}
	ids := newHarness(t)
	ids.run("doctor", "--json", "--message-ids")
	out := ids.out.String()
	if !strings.Contains(out, `\u0002registered.none.detail`) {
		t.Errorf("host texts are not marked:\n%s", out)
	}
	if !strings.Contains(out, "Configuration") && !strings.Contains(out, "configuration") {
		t.Errorf("the checks of Zaslon should stay sentences:\n%s", out)
	}
	if strings.Contains(out, `\u0002doctor.zaslon`) {
		t.Errorf("a check of Zaslon is marked:\n%s", out)
	}
}
