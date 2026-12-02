package textcat

import (
	"errors"
	"strings"
	"testing"
)

func TestText(t *testing.T) {
	c, err := Parse([]byte("a: \"hello {name}\"\nb: \"{x} and {y}\"\n"), nil)
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		id   string
		kv   []string
		want string
	}{
		{"a", []string{"name", "Zed"}, "hello Zed"},
		{"a", nil, "hello {name}"},
		{"b", []string{"x", "{y}", "y", "1"}, "{y} and 1"},
		{"a", []string{"name", "a\x1bb"}, "hello a?b"},
		{"a", []string{"name"}, "hello {name}"},
		{"nope", nil, MissingPrefix + "nope"},
	}
	for _, tt := range tests {
		if got := c.Text(tt.id, tt.kv...); got != tt.want {
			t.Errorf("Text(%q, %q) = %q, want %q", tt.id, tt.kv, got, tt.want)
		}
	}
	if got := strings.Join(c.Keys(), ","); got != "a,b" {
		t.Errorf("keys %s", got)
	}
	if !c.Has("a") || c.Has("z") {
		t.Error("Has")
	}
	if got := strings.Join(c.Placeholders("b"), ","); got != "x,y" {
		t.Errorf("placeholders %s", got)
	}
}

func TestErrorf(t *testing.T) {
	c := MustParse([]byte("e: \"failed {what}\"\n"), strings.ToUpper)
	cause := errors.New("boom")
	err := c.Errorf("e", cause, "what", "x")
	if !errors.Is(err, cause) || err.Error() != "failed X: boom" {
		t.Errorf("%v", err)
	}
	if got := c.Errorf("e", nil).Error(); got != "failed {what}" {
		t.Error(got)
	}
}

func TestParseErrors(t *testing.T) {
	for name, doc := range map[string]string{
		"empty":     "",
		"not map":   "- a\n",
		"duplicate": "a: x\na: y\n",
		"nested":    "a:\n  b: c\n",
	} {
		if _, err := Parse([]byte(doc), nil); err == nil {
			t.Errorf("%s: want an error", name)
		}
	}
}

func TestMustParsePanics(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("want a panic")
		}
	}()
	MustParse([]byte("- x"), nil)
}
