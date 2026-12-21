package policy

import (
	"strings"
	"testing"
)

func TestParseTemplate(t *testing.T) {
	t.Parallel()
	tests := []struct {
		raw     string
		allowed []string
		wantErr bool
		want    string
	}{
		{"plain text", nil, false, "plain text"},
		{"{cmd} did {path}", []string{"cmd", "path"}, false, "rm did /x"},
		{"{unknown}", []string{"cmd"}, true, ""},
		{"{unclosed", []string{"cmd"}, true, ""},
		{"", nil, false, ""},
	}
	for _, tc := range tests {
		tpl, err := parseTemplate(tc.raw, tc.allowed)
		if (err != nil) != tc.wantErr {
			t.Errorf("%q: err = %v, want error %v", tc.raw, err, tc.wantErr)
			continue
		}
		if err == nil {
			got := tpl.render(func(n string) string { return map[string]string{"cmd": "rm", "path": "/x"}[n] }, 100)
			if got != tc.want {
				t.Errorf("%q rendered %q, want %q", tc.raw, got, tc.want)
			}
		}
	}
}

func TestSanitize(t *testing.T) {
	t.Parallel()
	tests := []struct{ in, want string }{
		{"plain", "plain"},
		{"a\x1b[31mb", "a?[31mb"},
		{"a\u202eb", "a?b"},
		{"tab\there", "tab?here"},
		{"new\nline", "new?line"},
		{"\xff", "?"},
		{strings.Repeat("a", 20), strings.Repeat("a", 10) + "..."},
		{"", ""},
	}
	for _, tc := range tests {
		if got := sanitize(tc.in, 10); got != tc.want {
			t.Errorf("sanitize(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

// TestReasonCarriesNoAgentControlledBytes feeds hostile file names through the
// engine and checks that every text of the decision is free of control and
// invisible characters.
func TestReasonCarriesNoAgentControlledBytes(t *testing.T) {
	t.Parallel()
	e := newEngine(t, Options{})
	hostile := "/home/u/.ssh/id_rsa\x1b[2J\u202e\n" + strings.Repeat("x", 5000)
	for _, c := range []Call{
		{Tool: "Read", Paths: []string{hostile}, Cwd: testCwd, Home: testHome},
		{Tool: "Write", Paths: []string{"/work/proj/CLAUDE.md\x1b]0;x\x07"}, Write: true, Cwd: testCwd, Home: testHome},
	} {
		d := e.Evaluate(c, untrusted())
		for _, s := range []string{d.Reason, d.Intent, d.Alternative} {
			if strings.ContainsAny(s, "\x1b\x07\n\u202e") || len(s) > 2000 {
				t.Errorf("decision text carries hostile bytes: %q", s)
			}
		}
	}
}
