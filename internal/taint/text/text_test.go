package text

import (
	"errors"
	"testing"
)

func TestFormat(t *testing.T) {
	c, err := Parse([]byte("a: \"hello {name}, {name} and {other}\"\nb: plain\n"))
	if err != nil {
		t.Fatal(err)
	}
	if got := c.Format("a", "name", "x", "other", "y"); got != "hello x, x and y" {
		t.Errorf("Format = %q", got)
	}
	if got := c.Format("a", "name"); got != "hello {name}, {name} and {other}" {
		t.Errorf("a dangling name must be ignored, got %q", got)
	}
	if got := c.Format("missing"); got != "missing" {
		t.Errorf("unknown id = %q", got)
	}
}

func TestErrors(t *testing.T) {
	c := Catalog{"x": "went wrong: {why}", "y": "context"}
	if err := c.Errorf("x", "why", "disk"); err == nil || err.Error() != "went wrong: disk" {
		t.Errorf("Errorf = %v", err)
	}
	cause := errors.New("cause")
	if err := c.Wrap("y", cause); !errors.Is(err, cause) || err.Error() != "context: cause" {
		t.Errorf("Wrap = %v", err)
	}
	if err := c.Wrap("y", nil); err != nil {
		t.Errorf("Wrap(nil) = %v", err)
	}
	if err := c.WrapSentinel(cause, "x", "why", "w"); !errors.Is(err, cause) || err.Error() != "cause: went wrong: w" {
		t.Errorf("WrapSentinel = %v", err)
	}
}

func TestParseRejectsBadInput(t *testing.T) {
	if _, err := Parse([]byte("a: [")); err == nil {
		t.Error("broken YAML must fail")
	}
	if _, err := Parse([]byte("a: {b: c}")); err == nil {
		t.Error("a nested value is not a template")
	}
}
