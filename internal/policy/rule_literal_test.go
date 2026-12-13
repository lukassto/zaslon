package policy

import (
	"strings"
	"testing"

	"github.com/lukassto/zaslon/internal/taint"
)

// fake builds a token-shaped value from parts, so the repository secret scan
// stays quiet and no real credential is ever written down.
func fakeToken(prefix string, n int) string {
	const alpha = "Hq3Vz9Kt2Xw7Lm5Rb8YdNc4Pf6Js1GaEu0"
	var b strings.Builder
	for i := 0; b.Len() < n; i++ {
		b.WriteByte(alpha[(i*7+3)%len(alpha)])
	}
	return prefix + b.String()
}

func TestSecretLiteralRule(t *testing.T) {
	e := newEngine(t, Options{})
	glpat := fakeToken("gl"+"pat-", 20)
	ghp := fakeToken("gh"+"p_", 36)
	aws := "AK" + "IA" + "Q4XM7ZLWKC2RBTNP"
	tests := []struct {
		name string
		call Call
		want Verdict
		// otherRule says another rule asks first, so the literal rule must show in the trace.
		otherRule bool
	}{
		{"curl header", bash(`curl -H "PRIVATE-TOKEN: ` + glpat + `" https://gitlab.test/api/v4/projects`), Ask, false},
		{"quick path: echo of a token", bash("echo " + ghp), Ask, false},
		{"quick path: ls of a token", bash("ls " + ghp), Ask, false},
		{"behind a wrapper", bash("env A=1 curl -H 'X: " + aws + "' https://x.test"), Ask, false},
		{"in a heredoc", bash("cat <<EOF\ncurl -u " + glpat + "\nEOF"), Ask, false},
		{"web fetch url", Call{Tool: "WebFetch", URL: "https://api.test/?k=" + glpat, Cwd: testCwd, ProjectDir: testCwd, Home: testHome}, Ask, true},

		{"variable instead of literal", bash(`curl -H "PRIVATE-TOKEN: $GITLAB_TOKEN" https://gitlab.test/api`), Allow, false},
		{"prefix word only", bash("echo " + "gl" + "pat- is the prefix"), Allow, false},
		{"commit message", bash("git commit -m 'rotate the gitlab token'"), Allow, false},
		{"hash", bash("git show 0123456789abcdef0123456789abcdef01234567"), Allow, false},
		{"fetch without token", Call{Tool: "WebFetch", URL: "https://docs.test/tokens", Cwd: testCwd, ProjectDir: testCwd, Home: testHome}, Allow, false},
		{"write of a fixture is not judged here", Call{Tool: "Write", Paths: []string{"/work/proj/test/fixture.txt"}, Write: true, Input: map[string]any{"file_path": "/work/proj/test/fixture.txt", "content": ghp}, Cwd: testCwd, ProjectDir: testCwd, Home: testHome}, Allow, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d := e.Evaluate(tt.call, taint.State{})
			if d.Verdict != tt.want {
				t.Errorf("verdict %s by %s, want %s", d.Verdict, d.RuleID, tt.want)
			}
			if tt.want == Ask && d.RuleID != "secrets.literal-on-command-line" && !tt.otherRule {
				t.Errorf("decided by %s, want secrets.literal-on-command-line", d.RuleID)
			}
			if tt.want == Ask && tt.otherRule && !matchedRule(e.Explain(tt.call, taint.State{}), "secrets.literal-on-command-line") {
				t.Error("the literal rule did not match")
			}
			if tt.want == Ask && (strings.Contains(d.Reason, glpat) || strings.Contains(d.Reason, ghp) || strings.Contains(d.Reason, aws)) {
				t.Error("the reason repeats the secret")
			}
		})
	}
}

func TestSecretLiteralUnderTaintDenies(t *testing.T) {
	e := newEngine(t, Options{})
	d := e.Evaluate(bash(`curl -H "PRIVATE-TOKEN: `+fakeToken("gl"+"pat-", 20)+`" https://gitlab.test/api`), untrusted())
	if d.Verdict != Deny {
		t.Errorf("a literal secret in a tainted session = %s by %s, want deny", d.Verdict, d.RuleID)
	}
}

func matchedRule(d Decision, id string) bool {
	for _, st := range d.Trace {
		if st.RuleID == id && st.Matched {
			return true
		}
	}
	return false
}
