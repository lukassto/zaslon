package main

import (
	"reflect"
	"strings"
	"testing"
)

func TestParseYAMLValid(t *testing.T) {
	src := `# comment
name: zaslon   # trailing
quoted: "a: b # not a comment"
single: 'it''s'
empty: []
list:
  - one
  - "two words"
nested:
  key: value
items:
- id: A
  phrase: first phrase
- id: B
  phrase: second
-
  id: C
`
	n, err := parseYAML(src)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{
		"name": n.fields["name"].scalar, "quoted": n.fields["quoted"].scalar, "single": n.fields["single"].scalar,
		"nested": n.fields["nested"].fields["key"].scalar,
	}
	want := map[string]string{"name": "zaslon", "quoted": "a: b # not a comment", "single": "it's", "nested": "value"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	if l := n.fields["list"]; l.kind != kindList || len(l.items) != 2 || l.items[1].scalar != "two words" {
		t.Fatalf("bad list: %+v", l)
	}
	if e := n.fields["empty"]; e.kind != kindList || len(e.items) != 0 {
		t.Fatalf("bad empty list: %+v", e)
	}
	items := n.fields["items"].items
	if len(items) != 3 || items[1].fields["phrase"].scalar != "second" || items[2].fields["id"].scalar != "C" {
		t.Fatalf("bad items: %+v", items)
	}
}

func TestParseYAMLEmptyDocument(t *testing.T) {
	n, err := parseYAML("# only a comment\n\n")
	if err != nil || n.kind != kindMap || len(n.keys) != 0 {
		t.Fatalf("got %+v, %v", n, err)
	}
}

func TestParseYAMLErrors(t *testing.T) {
	for name, src := range map[string]string{
		"tab":            "a:\n\tb: c\n",
		"duplicate":      "a: 1\na: 2\n",
		"no colon":       "a: 1\njust text\n",
		"bad indent":     "a: 1\n   b: 2\n",
		"deep indent":    "a:\n  b: 1\n    c: 2\n",
		"list indent":    "- a\n   - b\n",
		"bad double":     "a: \"open\n",
		"bad single":     "a: 'open\n",
		"flow map":       "a: {b: c}\n",
		"block scalar":   "a: |\n  text\n",
		"anchor":         "a: &x 1\n",
		"quoted key":     "\"a\": 1\n",
		"trailing chars": "a: \"x\" y\n",
		"top list tail":  "- a\nb: c\n",
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := parseYAML(src); err == nil {
				t.Fatalf("expected an error for %q", src)
			}
		})
	}
}

func TestStripComment(t *testing.T) {
	for in, want := range map[string]string{
		"a: b # c":        "a: b ",
		`a: "x # y" # z`:  `a: "x # y" `,
		"a: b#c":          "a: b#c",
		"# all":           "",
		`a: "esc \" # y"`: `a: "esc \" # y"`,
		"a: 'x # y'":      "a: 'x # y'",
	} {
		if got := stripComment(in); got != want {
			t.Errorf("stripComment(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestNodeHelpers(t *testing.T) {
	n, err := parseYAML("s: v\nb: true\nbad: maybe\nl:\n  - a\nm:\n  - k: v\nempty:\n")
	if err != nil {
		t.Fatal(err)
	}
	if err := mapOf(n, "x", "s", "b", "bad", "l", "m", "empty"); err != nil {
		t.Fatal(err)
	}
	if err := mapOf(n, "x", "s"); err == nil || !strings.Contains(err.Error(), "unknown key") {
		t.Fatalf("expected unknown key, got %v", err)
	}
	if err := mapOf(n.fields["l"], "x"); err == nil {
		t.Fatal("expected not a map")
	}
	if b, err := boolField(n, "b", "x"); err != nil || !b {
		t.Fatalf("bool: %v %v", b, err)
	}
	if _, err := boolField(n, "bad", "x"); err == nil {
		t.Fatal("expected bool error")
	}
	if _, err := boolField(n, "absent", "x"); err == nil {
		t.Fatal("expected required error")
	}
	if _, err := requiredString(n, "l", "x"); err == nil {
		t.Fatal("expected single value error")
	}
	if v, err := scalarField(n, "absent", "x"); err != nil || v != "" {
		t.Fatalf("scalar: %q %v", v, err)
	}
	if _, err := stringList(n, "s", "x"); err == nil {
		t.Fatal("expected list error")
	}
	if _, err := stringList(n, "m", "x"); err == nil {
		t.Fatal("expected plain values error")
	}
	if l, err := stringList(n, "absent", "x"); err != nil || l != nil {
		t.Fatalf("absent list: %v %v", l, err)
	}
	if _, err := mapList(n, "s", "x"); err == nil {
		t.Fatal("expected list error")
	}
	if l, err := mapList(n, "absent", "x"); err != nil || l != nil {
		t.Fatalf("absent maplist: %v %v", l, err)
	}
}
