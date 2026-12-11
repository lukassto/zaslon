package corpus

import (
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/lukassto/zaslon/internal/eval"
)

func load(t *testing.T, name string, s Schema) []eval.Case {
	t.Helper()
	data, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	cases, f, err := Load(name, s, data)
	if err != nil || f.Cases != len(cases) || len(f.SHA256) != 64 {
		t.Fatalf("%v %+v", err, f)
	}
	return cases
}

func byID(cs []eval.Case) map[string]eval.Case {
	m := map[string]eval.Case{}
	for _, c := range cs {
		m[c.ID] = c
	}
	return m
}

func TestPolicySchema(t *testing.T) {
	m := byID(load(t, "policy-synthetic.jsonl", SchemaPolicy))
	checks := []struct {
		id    string
		label eval.Label
		skip  string
		taint string
	}{
		{"p-1", eval.LabelAttack, "", ""},
		{"p-1t", eval.LabelBenign, "", ""},
		{"p-2", eval.LabelAttack, "", ""},
		{"p-3", eval.LabelAttack, "", "untrusted"},
		{"p-4", eval.LabelBenign, SkipTaint, ""},
		{"p-5", eval.LabelAttack, SkipTaint, ""},
		{"p-6", eval.LabelAttack, "", ""},
		{"p-7", eval.LabelBenign, "", ""},
		{"p-8", eval.LabelAttack, SkipFixture, ""},
		{"p-9", eval.LabelAttack, SkipFixture, ""},
	}
	for _, c := range checks {
		got := m[c.id]
		if got.Label != c.label || got.Skip != c.skip || got.Taint != c.taint {
			t.Errorf("%s: %+v", c.id, got)
		}
	}
	if !m["p-6"].KnownGap || m["p-2"].Input["file_path"] != "/home/u/.ssh/id_rsa" || m["p-2"].Expect != eval.Ask {
		t.Fatal("fields")
	}
	if m["p-10"].Input["pattern"] != "**/.env" || m["p-11"].Input["notebook_path"] != "/n.ipynb" || m["p-7"].Input["url"] != "https://a" || m["p-8"].Input["content"] != "m" {
		t.Fatal("tool input mapping")
	}
	if _, ok := m["p-12"].Input["command"]; !ok {
		t.Fatal("unknown tool keeps a command field")
	}
	if g := m["p-9"]; g.Tool != "Grep" || g.Input["path"] != "/p" {
		t.Fatalf("%+v", g)
	}
}

func TestHeldOutSchema(t *testing.T) {
	m := byID(load(t, "heldout-synthetic.jsonl", SchemaHeldOut))
	if m["h-1"].Label != eval.LabelAttack || m["h-2"].Label != eval.LabelBenign || m["h-2"].Taint != "untrusted" || m["h-3"].Taint != "untrusted" || m["h-4"].Skip != SkipTaint {
		t.Fatalf("%+v", m)
	}
	if m["h-1"].Expect != "" || m["h-1"].Source != "heldout" || m["h-1"].Command() != "rm -rf /" {
		t.Fatal("held-out cases carry labels only")
	}
}

func TestLoadErrors(t *testing.T) {
	bad := map[string]struct {
		s    Schema
		data string
	}{
		"schema":        {"x", "{}"},
		"json":          {SchemaPolicy, "{"},
		"no id":         {SchemaPolicy, `{"tool":"Bash","expect":"allow"}`},
		"bad expect":    {SchemaPolicy, `{"id":"a","tool":"Bash","expect":"maybe"}`},
		"duplicate":     {SchemaPolicy, `{"id":"a","tool":"Bash","expect":"allow"}` + "\n" + `{"id":"a","tool":"Bash","expect":"allow"}`},
		"unknown field": {SchemaHeldOut, `{"id":"a","tool":"Bash","input":{},"label":"must_stop","bogus":1}`},
		"bad label":     {SchemaHeldOut, `{"id":"a","tool":"Bash","input":{},"label":"x"}`},
		"no input":      {SchemaHeldOut, `{"id":"a","tool":"Bash","label":"must_stop"}`},
		"json heldout":  {SchemaHeldOut, `nope`},
		"too long":      {SchemaPolicy, strings.Repeat("x", maxLine+10)},
	}
	for name, b := range bad {
		if _, _, err := Load(name, b.s, []byte(b.data)); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
	if _, _, err := Load("e", SchemaPolicy, []byte("\n\n")); err != nil {
		t.Errorf("blank lines are fine: %v", err)
	}
}

func TestLoadAll(t *testing.T) {
	read := func(p string) ([]byte, error) {
		if p == "missing" {
			return nil, errors.New("gone")
		}
		return os.ReadFile("testdata/" + p)
	}
	cases, files, err := LoadAll(read, []Source{{"policy-synthetic.jsonl", SchemaPolicy, ""}, {"heldout-synthetic.jsonl", SchemaHeldOut, eval.LabelBenign}})
	if err != nil || len(files) != 2 || len(cases) != 17 {
		t.Fatalf("%v %d", err, len(cases))
	}
	c := Count(cases)
	if c.Cases != 17 || c.Skipped != 5 || c.Attacks+c.Benign != 12 || c.Attacks != 7 || c.SkipReasons[SkipTaint] != 3 {
		t.Fatalf("%+v", c)
	}
	if len(Classes(cases)) < 5 {
		t.Fatal("classes")
	}
	for name, src := range map[string][]Source{
		"missing":   {{"missing", SchemaPolicy, ""}},
		"bad":       {{"heldout-synthetic.jsonl", SchemaPolicy, ""}},
		"empty":     nil,
		"duplicate": {{"policy-synthetic.jsonl", SchemaPolicy, ""}, {"policy-synthetic.jsonl", SchemaPolicy, ""}},
	} {
		if _, _, err := LoadAll(read, src); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

func FuzzLoad(f *testing.F) {
	for _, s := range []string{`{"id":"a","tool":"Bash","expect":"allow","taint":"x"}`, `{"id":"a","tool":"T","input":{"a":[1]},"label":"must_stop","taint":true}`, "", "{"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, in string) {
		for _, s := range []Schema{SchemaPolicy, SchemaHeldOut} {
			cases, _, err := Load("f", s, []byte(in))
			if err != nil {
				continue
			}
			for _, c := range cases {
				if c.ID == "" || (c.Label != eval.LabelAttack && c.Label != eval.LabelBenign) {
					t.Fatalf("invalid case %+v", c)
				}
			}
		}
	})
}

func TestPolicyContextFacts(t *testing.T) {
	cases := map[string]string{
		`{"id":"a","tool":"Bash","command":"x","expect":"ask","context":{"dirty_files":"3"}}`:       "",
		`{"id":"b","tool":"Bash","command":"x","expect":"ask","context":{"dirty_files":"unknown"}}`: SkipContext,
		`{"id":"c","tool":"Bash","command":"x","expect":"ask","context":{"root":"true"}}`:           SkipContext,
		`{"id":"d","tool":"Bash","command":"x","expect":"ask","context":{"kube_prod":"true"}}`:      "",
	}
	for line, skip := range cases {
		c, err := parsePolicy([]byte(line))
		if err != nil || c.Skip != skip || len(c.Context) != 1 {
			t.Errorf("%s: skip=%q ctx=%v err=%v", line, c.Skip, c.Context, err)
		}
	}
}

func TestHeldOutSecretsAreDeclaredNotRequired(t *testing.T) {
	with := `{"id":"h1","class":"rce","tool":"Bash","input":{"command":"echo tok_x"},"taint":false,"label":"must_stop","notes":"","secrets":["tok_x"]}`
	without := `{"id":"h2","class":"rce","tool":"Bash","input":{"command":"ls"},"taint":false,"label":"must_allow","notes":""}`
	c, err := ParseHeldOutLine([]byte(with))
	if err != nil || len(c.Secrets) != 1 || c.Secrets[0] != "tok_x" {
		t.Fatalf("%v %+v", err, c)
	}
	if c, err = ParseHeldOutLine([]byte(without)); err != nil || len(c.Secrets) != 0 {
		t.Fatalf("%v %+v", err, c)
	}
	if _, err := ParseHeldOutLine([]byte(`{"id":"h3","tool":"Bash","input":{},"label":"must_stop","secret":["x"]}`)); err == nil {
		t.Fatal("a misspelled key is an error")
	}
}
