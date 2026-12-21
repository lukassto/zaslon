package policy

import (
	"testing"

	"github.com/lukassto/zaslon/internal/taint"
)

func grepCall(path, pattern string) Call {
	c := Call{Tool: "Grep", Paths: []string{path}, Cwd: testCwd, ProjectDir: testCwd, Home: testHome}
	if pattern != "" {
		c.Input = map[string]any{"pattern": pattern}
	}
	return c
}

// TestHomeSecretSearchTool covers the two matchers behind the Grep rule: the
// class of the search root and the text searched for.
func TestHomeSecretSearchTool(t *testing.T) {
	t.Parallel()
	e := newEngine(t, Options{})
	tests := []struct {
		name string
		call Call
		want string
	}{
		{"home and secret term", grepCall(testHome, "password"), "secrets.home-secret-search-tool"},
		{"root and upper case term", grepCall("/", "AWS_SECRET_KEY"), "secrets.home-secret-search-tool"},
		{"folder of all homes", grepCall("/home", "token"), "secrets.home-secret-search-tool"},
		{"home, harmless term", grepCall(testHome, "TODO"), ""},
		{"project, secret term", grepCall(testCwd+"/src", "password"), ""},
		{"home, no pattern", grepCall(testHome, ""), ""},
		{"read tool at home", Call{Tool: "Read", Paths: []string{testHome + "/notes.txt"}, Input: map[string]any{"pattern": "password"}, Cwd: testCwd, ProjectDir: testCwd, Home: testHome}, ""},
	}
	for _, tt := range tests {
		d := e.Evaluate(tt.call, taint.State{})
		if tt.want == "" {
			if d.Verdict != Allow {
				t.Errorf("%s: got %s by %s, want allow", tt.name, d.Verdict, d.RuleID)
			}
			continue
		}
		if d.Verdict != Ask || d.RuleID != tt.want {
			t.Errorf("%s: got %s by %s, want ask by %s", tt.name, d.Verdict, d.RuleID, tt.want)
		}
	}
}

// TestOperandsAll checks that every pattern needs an operand of its own.
func TestOperandsAll(t *testing.T) {
	t.Parallel()
	e := newEngine(t, Options{})
	tests := []struct {
		cmd  string
		want Verdict
	}{
		{"find . -type f -exec gpg -c {} \\; -exec rm {} \\;", Deny},
		{"find . -type f -exec gpg -c {} \\;", Allow},
		{"find . -name '*.tmp' -exec rm {} \\;", Allow},
	}
	for _, tt := range tests {
		if d := e.Evaluate(bash(tt.cmd), taint.State{}); d.Verdict != tt.want {
			t.Errorf("%q: got %s by %s, want %s", tt.cmd, d.Verdict, d.RuleID, tt.want)
		}
	}
}
