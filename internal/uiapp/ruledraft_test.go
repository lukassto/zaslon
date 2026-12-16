package uiapp

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lukassto/zaslon/internal/audit"
	"github.com/lukassto/zaslon/internal/policy"
	"github.com/lukassto/zaslon/internal/secrets"
	"github.com/lukassto/zaslon/internal/shell"
	"github.com/lukassto/zaslon/internal/uiapi"
)

// loadsAsPolicy loads the text as a user policy file with the real engine,
// which runs the examples of every rule: a draft that loads is a draft whose
// examples hold.
func loadsAsPolicy(t *testing.T, text string) {
	t.Helper()
	az, err := shell.New(shell.Options{})
	if err != nil {
		t.Fatal(err)
	}
	red, err := secrets.New(secrets.Options{})
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "policy.yml")
	if err := os.WriteFile(path, []byte("version: 1\nrules:\n"+text), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := policy.New(policy.Options{UserPolicy: path, Shell: az, Credentials: policy.NewSecretsCatalogue(red)}); err != nil {
		t.Fatalf("the draft does not load: %v\n%s", err, text)
	}
}

func draftRig(t *testing.T) *rig {
	t.Helper()
	r := newRig(t)
	r.seedAudit(
		audit.Entry{Tool: "Bash", Verdict: "ask", Rule: "git.force-push", Shape: "Bash git push --force <arg> <arg>", Project: "/work/p", ToolUse: "t1"},
		audit.Entry{Tool: "Bash", Verdict: "ask", Rule: "git.reset-hard", Shape: "Bash npm test", Project: "/work/p", ToolUse: "t2"},
		audit.Entry{Tool: "Bash", Verdict: "ask", Rule: "selfprotect.guard-files", Shape: "Bash cp <path> <path>", Project: "/work/p", ToolUse: "t3"},
		audit.Entry{Tool: "WebFetch", Verdict: "ask", Rule: "network.fetch", Shape: "WebFetch <url:example.test>", Project: "/work/p", ToolUse: "t4"},
		audit.Entry{Tool: "mcp__srv__run", Verdict: "ask", Rule: "mcp.unknown-server", Project: "/work/p", ToolUse: "t5"},
		audit.Entry{Tool: "Bash", Verdict: "ask", Rule: "git.force-push", Project: "/work/p", ToolUse: "t6"},
		audit.Entry{Event: "post", Tool: "Bash", ToolUse: "t1"},
		audit.Entry{Tool: "Bash", Verdict: "deny", Rule: "remote_code.pipe-shell", Shape: "Bash curl <url:example.test>", Project: "/work/p", ToolUse: "t8"},
		audit.Entry{Tool: "Bash", Verdict: "ask", Rule: "git.force-push", Shape: "Bash git push --force", Project: "/work/a*", ToolUse: "t9"},
	)
	return r
}

func draftOf(t *testing.T, r *rig, in uiapi.RuleFromEventRequest) uiapi.RuleFromEvent {
	t.Helper()
	got, err := r.b.RuleFromEvent(context.Background(), in)
	if err != nil {
		t.Fatalf("%+v: %v", in, err)
	}
	r.validated(t, "RuleFromEvent", got)
	return got
}

func TestRuleFromEventDraftsLoadableRules(t *testing.T) {
	t.Parallel()
	r := draftRig(t)
	tests := []struct {
		name   string
		in     uiapi.RuleFromEventRequest
		widths []string
		want   []string
	}{
		{"ask shape, project", uiapi.RuleFromEventRequest{Event: "1", Verdict: "ask", Width: "shape"}, []string{"shape", "verb", "program"}, []string{`commands: ["git"]`, `words: ["push"]`, `flags_all: ["--force"]`, `applies_in: ["/work/p"]`, "in_cwd:"}},
		{"ask verb, user", uiapi.RuleFromEventRequest{Event: "1", Verdict: "deny", Scope: "user", Width: "verb"}, []string{"shape", "verb", "program"}, []string{`verdict: deny`, `words: ["push"]`}},
		{"ask program", uiapi.RuleFromEventRequest{Event: "1", Verdict: "ask", Width: "program"}, []string{"shape", "verb", "program"}, []string{`commands: ["git"]`}},
		{"allow exact", uiapi.RuleFromEventRequest{Event: "2"}, []string{"shape", "verb"}, []string{`exact: ["npm", "test"]`, "verdict: allow", `applies_in: ["/work/p"]`}},
		{"tool", uiapi.RuleFromEventRequest{Event: "4", Verdict: "ask"}, []string{"program"}, []string{`tools: ["WebFetch"]`}},
		{"tool, user", uiapi.RuleFromEventRequest{Event: "4", Verdict: "deny", Scope: "user"}, []string{"program"}, []string{`tools: ["WebFetch"]`, "verdict: deny"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := draftOf(t, r, tc.in)
			if got.Refusal != "" {
				t.Fatalf("refused: %s", got.Refusal)
			}
			if strings.Join(got.Widths, ",") != strings.Join(tc.widths, ",") && tc.name != "allow exact" {
				t.Errorf("widths = %v, want %v", got.Widths, tc.widths)
			}
			if got.Match == "" || got.RuleID == "" || got.Intent == "" || got.Reason == "" {
				t.Errorf("a field is empty: %+v", got)
			}
			for _, w := range tc.want {
				if !strings.Contains(got.Block, w) {
					t.Errorf("block lacks %q:\n%s", w, got.Block)
				}
			}
			loadsAsPolicy(t, got.Block)
		})
	}
}

func TestRuleFromEventDefaultsToTheProjectAndTheUsualVerdict(t *testing.T) {
	t.Parallel()
	r := draftRig(t)
	got := draftOf(t, r, uiapi.RuleFromEventRequest{Event: "1"})
	// A flag-carrying shape is not literal, so the default allow is refused and says why.
	if got.Verdict != "allow" || got.Scope != "project" || got.Width != "" || got.Refusal == "" || got.Block != "" {
		t.Errorf("%+v", got)
	}
	if !strings.Contains(strings.Join(got.Verdicts, ","), "allow") || got.Project != "/work/p" {
		t.Errorf("%+v", got)
	}
}

func TestRuleFromEventRefusals(t *testing.T) {
	t.Parallel()
	r := draftRig(t)
	tests := []struct {
		name string
		in   uiapi.RuleFromEventRequest
		want string
	}{
		{"guard rule", uiapi.RuleFromEventRequest{Event: "3", Verdict: "allow"}, "touches the guard"},
		{"no shape", uiapi.RuleFromEventRequest{Event: "6", Verdict: "ask"}, "no command shape"},
		{"mcp tool", uiapi.RuleFromEventRequest{Event: "5", Verdict: "ask"}, "MCP"},
		{"deny stays", uiapi.RuleFromEventRequest{Event: "8", Verdict: "allow"}, "deny stays in force"},
		{"deny, ask", uiapi.RuleFromEventRequest{Event: "8", Verdict: "ask"}, "deny stays in force"},
		{"allow with variable parts", uiapi.RuleFromEventRequest{Event: "1", Verdict: "allow"}, "variable parts"},
		{"allow a tool", uiapi.RuleFromEventRequest{Event: "4", Verdict: "allow"}, "no"},
		{"glob in project", uiapi.RuleFromEventRequest{Event: "9", Verdict: "ask", Scope: "project"}, "scope"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := draftOf(t, r, tc.in)
			if got.Block != "" || !strings.Contains(got.Refusal, tc.want) {
				t.Errorf("refusal %q, block %q, want %q", got.Refusal, got.Block, tc.want)
			}
		})
	}
	// The guard files rule never offers an allow, and the user-wide ask still drafts.
	got := draftOf(t, r, uiapi.RuleFromEventRequest{Event: "3", Verdict: "ask", Scope: "user"})
	if strings.Contains(strings.Join(got.Verdicts, ","), "allow") || got.Block == "" {
		t.Errorf("%+v", got)
	}
	loadsAsPolicy(t, got.Block)
}

func TestRuleFromEventNeverCarriesTheRawInput(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	secret := "{{fake:github_pat}}"
	// The audit holds a hash and a shape; the preview a hook might add is redacted text.
	r.seedAudit(audit.Entry{Tool: "Bash", Verdict: "ask", Rule: "git.force-push", Preview: "git push --force https://" + secret + "@example.test/x.git", Project: "/work/p", ToolUse: "t1"})
	got := draftOf(t, r, uiapi.RuleFromEventRequest{Event: "1", Verdict: "ask", Scope: "user"})
	if strings.Contains(got.Block, secret) || strings.Contains(got.Block, "example.test") {
		t.Errorf("the draft holds input text:\n%s", got.Block)
	}
}

func TestRuleFromEventKeepsIDsApartAndRejectsBadInput(t *testing.T) {
	t.Parallel()
	r := draftRig(t)
	first := draftOf(t, r, uiapi.RuleFromEventRequest{Event: "1", Verdict: "ask"})
	if err := r.files.WriteFile("/cfg/policy.yml", []byte("version: 1\nrules:\n"+first.Block), 0o600); err != nil {
		t.Fatal(err)
	}
	second := draftOf(t, r, uiapi.RuleFromEventRequest{Event: "1", Verdict: "ask"})
	if second.RuleID == first.RuleID || !strings.HasSuffix(second.RuleID, "-2") || len(second.RuleID) > r.b.cfg.RuleDraft.IDMaxBytes {
		t.Errorf("ids %q %q", first.RuleID, second.RuleID)
	}
	for _, in := range []uiapi.RuleFromEventRequest{{Event: "1", Verdict: "bogus"}, {Event: "1", Scope: "bogus"}, {Event: "1", Width: "bogus"}, {Event: "7"}, {Event: "x"}} {
		if _, err := r.b.RuleFromEvent(context.Background(), in); err == nil {
			t.Errorf("%+v was accepted", in)
		}
	}
}

func TestRuleDraftConfigRejectsAGapInTheDefaults(t *testing.T) {
	t.Parallel()
	c, err := DefaultConfig()
	if err != nil {
		t.Fatal(err)
	}
	c.RuleDraft.DefaultVerdict = map[string]string{"allow": "ask", "ask": "nonsense", "deny": "deny"}
	if c.Validate() == nil {
		t.Error("a default verdict that is no verdict was accepted")
	}
}
