package mcphost

import (
	"errors"
	"strings"
	"testing"
)

func base() Definition {
	return Definition{
		Scope: ScopeUser, Name: "gh", Type: "stdio", Command: "npx", Args: []string{"-y", "gh-mcp"},
		Env: map[string]string{"TOKEN": "${GH_TOKEN}", "MODE": "ro"},
	}
}

func TestDigestIsStable(t *testing.T) {
	a := digestOf(t, base())
	if len(a) != 64 || a != digestOf(t, base()) {
		t.Fatalf("digest %q is not stable", a)
	}
	// Scope and name are where the definition was found, not what it launches.
	moved := base()
	moved.Scope, moved.Name = ScopeProject, "other"
	if digestOf(t, moved) != a {
		t.Error("scope and name must not change the digest")
	}
}

func TestDigestChanges(t *testing.T) {
	want := digestOf(t, base())
	for _, tc := range []struct {
		name   string
		change func(*Definition)
		same   bool
	}{
		{"command", func(d *Definition) { d.Command = "uvx" }, false},
		{"argument value", func(d *Definition) { d.Args = []string{"-y", "gh-mcp2"} }, false},
		{"argument order", func(d *Definition) { d.Args = []string{"gh-mcp", "-y"} }, false},
		{"extra argument", func(d *Definition) { d.Args = append(d.Args, "--x") }, false},
		{"url", func(d *Definition) { d.URL = "https://x.example" }, false},
		{"transport", func(d *Definition) { d.Type = "sse" }, false},
		{"header name", func(d *Definition) { d.HeaderNames = []string{"Authorization"} }, false},
		{"headers helper", func(d *Definition) { d.HeadersHelper = "get-headers" }, false},
		{"literal env value", func(d *Definition) { d.Env["MODE"] = "rw" }, false},
		{"env reference text", func(d *Definition) { d.Env["TOKEN"] = "${OTHER}" }, false},
		{"env name added", func(d *Definition) { d.Env["NEW"] = "x" }, false},
		{"literal replaces reference", func(d *Definition) { d.Env["TOKEN"] = "abc" }, false},
		{"reference with default is literal", func(d *Definition) { d.Env["TOKEN"] = "${GH_TOKEN:-abc}" }, false},
		{"default stdio type written out", func(d *Definition) { d.Type = "" }, true},
		{"invalid flag with same fields is not a change of text", func(d *Definition) { d.Reason = "ignored" }, true},
		{"header value is not identity", func(d *Definition) {}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := base()
			d.Env = map[string]string{"TOKEN": "${GH_TOKEN}", "MODE": "ro"}
			tc.change(&d)
			if got := digestOf(t, d) == want; got != tc.same {
				t.Errorf("same digest = %v, want %v", got, tc.same)
			}
		})
	}
}

func TestDigestNeedsKeyAndSeparatesKeys(t *testing.T) {
	lim := testLimits(t)
	if _, err := Identify(base(), []byte("short"), lim); !errors.Is(err, ErrKey) {
		t.Fatalf("got %v, want ErrKey", err)
	}
	other, err := Identify(base(), []byte(strings.Repeat("z", 32)), lim)
	if err != nil || other.Digest == digestOf(t, base()) {
		t.Errorf("another key must give another digest for a literal env value: %v", err)
	}
	// Without a literal value no key enters the digest.
	ref := Definition{Command: "c", Env: map[string]string{"A": "${A}"}}
	e2, _ := Identify(ref, []byte(strings.Repeat("z", 32)), lim)
	if e2.Digest != digestOf(t, ref) {
		t.Error("a reference only definition must not depend on the key")
	}
}

func TestDigestHoldsNoLiteralValue(t *testing.T) {
	d := base()
	d.Env["SECRET"] = "hunter2-literal-value"
	e, err := Identify(d, testKey, testLimits(t))
	if err != nil {
		t.Fatal(err)
	}
	dump := e.Digest + strings.Join(e.Summary.EnvNames, ",")
	if strings.Contains(dump, "hunter2") || strings.Join(e.Summary.EnvNames, ",") != "MODE,SECRET,TOKEN" {
		t.Errorf("summary leaks or lacks names: %+v", e.Summary)
	}
}

func TestIdentifyInvalid(t *testing.T) {
	e, err := Identify(Definition{Name: "x", Invalid: true, Reason: "why"}, testKey, testLimits(t))
	if err != nil || !e.Invalid || e.Digest != "" || e.Reason != "why" {
		t.Fatalf("got %+v, %v", e, err)
	}
}

func TestDigestGolden(t *testing.T) {
	// The value was computed outside Go from the canonical text
	// {"v":1,"type":"stdio",...} with a trailing newline. A fixed digest keeps the canonical form from changing by accident: a
	// changed form would suspend every stored trust record.
	d := Definition{Command: "npx", Args: []string{"-y", "p"}, Env: map[string]string{"A": "${A}"}}
	const want = "846f7838ce7256cc4930ce2bd3bdebed188c07a116995101ed95e1c65143b462"
	if got := digestOf(t, d); got != want {
		t.Errorf("canonical digest changed: %s", got)
	}
}
