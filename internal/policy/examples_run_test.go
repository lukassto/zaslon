package policy

import (
	"strings"
	"testing"

	"github.com/lukassto/zaslon/internal/taint"
)

const goodPack = `version: 1
rules:
  - id: user.terraform-apply
    commands: [terraform]
    words: [apply]
    verdict: ask
    reason: "terraform apply changes real infrastructure."
    message: "terraform apply changes infrastructure."
    fix_suggestion: "Run terraform plan and show the output."
    examples:
      match: ["terraform apply"]
      not_match: ["terraform plan"]
`

func checkOne(t *testing.T, raw string) []RuleReport {
	t.Helper()
	reports, err := CheckRules(Options{
		FS: &fakeFS{}, Shell: testShell(t), Credentials: testCreds(t),
	}, []RuleSource{{Path: "/p/pack.yml", Raw: []byte(raw)}})
	if err != nil {
		t.Fatal(err)
	}
	return reports
}

func TestCheckRules(t *testing.T) {
	t.Parallel()
	second := strings.TrimPrefix(goodPack, "version: 1\nrules:\n")
	tests := []struct {
		name   string
		raw    string
		wantOK bool
		errHas string
	}{
		{"passing rule", goodPack, true, ""},
		{"match example that does not match", strings.Replace(goodPack, `match: ["terraform apply"]`, `match: ["terraform plan"]`, 1), false, ""},
		{"not_match example that matches", strings.Replace(goodPack, `not_match: ["terraform plan"]`, `not_match: ["terraform apply"]`, 1), false, ""},
		{"no not_match example", strings.Replace(goodPack, "      not_match: [\"terraform plan\"]\n", "", 1), false, "one match and one not_match"},
		{"wrong id prefix", strings.Replace(goodPack, "user.terraform-apply", "git.mine", 1), false, "must start with"},
		{"unknown field", strings.Replace(goodPack, "verdict: ask", "verdict: ask\n    bogus: 1", 1), false, "bogus"},
		{"duplicate id", goodPack + second, false, "duplicate"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			reports := checkOne(t, tt.raw)
			ok := len(reports) > 0
			var errs []string
			for _, r := range reports {
				ok = ok && r.Passed()
				if r.Err != nil {
					errs = append(errs, r.Err.Error())
				}
			}
			errText := strings.Join(errs, "; ")
			if ok != tt.wantOK {
				t.Fatalf("passed = %v, want %v: %+v", ok, tt.wantOK, reports)
			}
			if tt.errHas != "" && !strings.Contains(errText, tt.errHas) {
				t.Errorf("error %q does not contain %q", errText, tt.errHas)
			}
		})
	}
}

func TestCheckRulesRunsEveryExample(t *testing.T) {
	t.Parallel()
	raw := strings.Replace(goodPack, `match: ["terraform apply"]`, `match: ["terraform apply", "terraform apply -auto-approve"]`, 1)
	r := checkOne(t, raw)[0]
	if len(r.Examples) != 3 {
		t.Fatalf("examples = %d, want 3", len(r.Examples))
	}
}

// TestBuiltinTextsForTheAgent proves that every deny and ask rule has a cause
// the agent can read, and that the written fix suggestions are short, use no
// placeholders and stay clear of secret-shaped text.
func TestBuiltinTextsForTheAgent(t *testing.T) {
	t.Parallel()
	fixes := 0
	for _, s := range loadAllSpecs(t) {
		if s.Verdict == Allow {
			continue
		}
		if s.Message == "" && s.Reason == "" {
			t.Errorf("rule %s has neither a message nor a reason", s.ID)
		}
		if s.FixSuggestion == "" {
			continue
		}
		fixes++
		for name, text := range map[string]string{"message": s.Message, "fix_suggestion": s.FixSuggestion} {
			if strings.ContainsAny(text, "{}\n") || len(text) > 200 {
				t.Errorf("rule %s: %s must be one short line without placeholders: %q", s.ID, name, text)
			}
			if strings.Contains(text, "BEGIN ") || strings.Contains(text, "AKIA") || strings.Contains(text, "ghp_") {
				t.Errorf("rule %s: %s looks like it holds a secret", s.ID, name)
			}
		}
		if s.Message == "" {
			t.Errorf("rule %s has a fix_suggestion but no message", s.ID)
		}
	}
	if fixes < 40 {
		t.Errorf("%d rules have a fix_suggestion, want at least 40", fixes)
	}
}

func TestMessageAndFixReachTheDecision(t *testing.T) {
	t.Parallel()
	e := newEngine(t, Options{})
	d := e.Evaluate(bash("git push --force origin main"), taint.State{})
	if d.Message == "" || d.FixSuggestion == "" {
		t.Errorf("decision lacks message or fix: %+v", d)
	}
}

const fakeSecretPack = `version: 1
rules:
  - id: user.deploy
    commands: [deploy]
    verdict: ask
    reason: "deploy changes real systems."
    message: "deploy changes systems."
    fix_suggestion: "Read the secret from a variable."
    examples:
      match: ["deploy --token {{fake:gitlab_pat}}", "VAULT_TOKEN={{fake:vault_token}} deploy"]
      not_match: ["status --token $TOKEN", "echo {{fake:gitlab_pat_placeholder}}"]
`

func TestExampleCallExpandsFakeSecrets(t *testing.T) {
	t.Parallel()
	e := newEngine(t, Options{})
	got := e.exampleCall("VAULT_TOKEN={{fake:vault_token}} deploy").Command
	if strings.Contains(got, "{{") || !strings.HasPrefix(got, "VAULT_TOKEN=hv"+"s.") {
		t.Fatalf("placeholder not expanded: %d bytes", len(got))
	}
}

func TestExamplesReportThePlaceholderForm(t *testing.T) {
	t.Parallel()
	for _, r := range checkOne(t, fakeSecretPack) {
		if !r.Passed() {
			t.Fatalf("rule %s: %v %+v", r.ID, r.Err, r.Examples)
		}
		for _, x := range r.Examples {
			if strings.Contains(x.Input, "hv"+"s.") || strings.Contains(x.Input, "glp"+"at-") {
				t.Errorf("result input holds an expanded value")
			}
		}
	}
}

func TestExamplesRejectAnUnknownFakeSecret(t *testing.T) {
	t.Parallel()
	bad := strings.Replace(fakeSecretPack, "{{fake:gitlab_pat}}", "{{fake:gitlab_typo}}", 1)
	reports := checkOne(t, bad)
	if len(reports) != 1 || reports[0].Err == nil || !strings.Contains(reports[0].Err.Error(), "gitlab_typo") {
		t.Fatalf("want a load error naming the placeholder, got %+v", reports)
	}
}
