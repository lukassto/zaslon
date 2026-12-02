package messages

import (
	"strings"
	"testing"
)

func TestTextFillsPlaceholders(t *testing.T) {
	c, err := Parse([]byte("a.b: 'hello {name}, {name} and {other}'\n"))
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name string
		kv   []string
		want string
	}{
		{"all given", []string{"name", "Ada", "other", "Bo"}, "hello Ada, Ada and Bo"},
		{"missing stays visible", []string{"name", "Ada"}, "hello Ada, Ada and {other}"},
		{"odd trailing key ignored", []string{"name", "Ada", "other"}, "hello Ada, Ada and {other}"},
		{"unknown parameter ignored", []string{"name", "Ada", "other", "Bo", "x", "y"}, "hello Ada, Ada and Bo"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := c.Text("a.b", tt.kv...); got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestParametersAreDataNotTemplates(t *testing.T) {
	c, _ := Parse([]byte("k: 'run {cmd} then {other}'\n"))
	got := c.Text("k", "cmd", "{other}", "other", "X")
	if got != "run {other} then X" {
		t.Errorf("a value was expanded as a template: %q", got)
	}
}

func TestParametersAreSanitised(t *testing.T) {
	c, _ := Parse([]byte("k: 'saw {v}'\n"))
	got := c.Text("k", "v", "a\nzaslon: denied [x]\u202e\x1b[31m "+strings.Repeat("z", 500))
	if strings.ContainsAny(got, "\n\x1b\u202e") {
		t.Errorf("control characters survived: %q", got)
	}
	if len([]rune(got)) > maxParam+20 {
		t.Errorf("value was not capped: %d runes", len([]rune(got)))
	}
}

func TestMissingKey(t *testing.T) {
	c, _ := Parse([]byte("a: b\n"))
	if got := c.Text("nope\n"); !strings.HasPrefix(got, "[missing message key] nope") || strings.Contains(got, "\n") {
		t.Errorf("got %q", got)
	}
}

func TestParseErrors(t *testing.T) {
	for name, doc := range map[string]string{
		"not yaml":   "a: [",
		"number":     "a: 1\n",
		"list":       "a: [x]\n",
		"duplicate":  "a: x\na: y\n",
		"top list":   "- a\n",
		"nested bad": "a:\n  b: 2\n",
	} {
		if _, err := Parse([]byte(doc)); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	c, err := Parse(nil)
	if err != nil || len(c.Keys()) != 0 {
		t.Errorf("empty catalog: %v %v", c, err)
	}
}

func TestNestedSectionsFlatten(t *testing.T) {
	c, err := Parse([]byte("a:\n  b: one\n  c:\n    d: two\n"))
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(c.Keys(), ","); got != "a.b,a.c.d" {
		t.Errorf("keys = %s", got)
	}
	if tm, ok := c.Template("a.c.d"); !ok || tm != "two" {
		t.Errorf("template = %q %v", tm, ok)
	}
}

func TestPlaceholders(t *testing.T) {
	got := Placeholders("{b} {a} {b} {A} {1x} {a_1} { a }")
	if strings.Join(got, ",") != "a,a_1,b" {
		t.Errorf("got %v", got)
	}
}

func TestDefaultCatalogLoads(t *testing.T) {
	c, err := Default()
	if err != nil || len(c.Keys()) < 50 {
		t.Fatalf("%v, %d keys", err, len(c.Keys()))
	}
}

func FuzzText(f *testing.F) {
	f.Add("{a}{b}", "a", "{b}")
	f.Add("}{", "", "")
	f.Fuzz(func(t *testing.T, tmpl, name, value string) {
		c := &Catalog{templates: map[string]string{"k": tmpl}}
		out := c.Text("k", name, value)
		if strings.Contains(out, "\n") && !strings.Contains(tmpl, "\n") {
			t.Errorf("a parameter introduced a line break: %q", out)
		}
	})
}
