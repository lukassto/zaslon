package policy

import (
	"strings"
	"testing"
	"time"

	"github.com/lukassto/zaslon/internal/taint"
)

const (
	userPath    = "/home/u/.config/zaslon/policy.yaml"
	projectPath = "/work/proj/.zaslon/policy.yaml"
)

func policyEngine(t *testing.T, user, project string, pinned ...string) (*Engine, error) {
	t.Helper()
	files := map[string]string{}
	if user != "" {
		files[userPath] = user
	}
	if project != "" {
		files[projectPath] = project
	}
	hs := HashSet{}
	for _, h := range pinned {
		hs[h] = struct{}{}
	}
	return New(Options{
		FS: &fakeFS{files: files}, Shell: testShell(t), Credentials: testCreds(t), UserPolicy: userPath, ProjectPolicy: projectPath,
		Trust: hs, Now: func() time.Time { return mustTime("2026-12-01T00:00:00Z") },
	})
}

const userRules = `
version: 1
rules:
  - id: user.deploy-script
    commands: [deploy.sh]
    verdict: ask
    reason: "The deploy script changes production ({cmd})."
    intent: run the deploy script
    examples:
      match: ["./deploy.sh --prod"]
      not_match: ["./build.sh"]
  - id: user.no-prod-host
    hosts_any: ["*.prod.example.com"]
    bare_hosts: true
    verdict: deny
    reason: "{cmd} would contact the production host {host}."
    examples:
      match: ["curl https://api.prod.example.com/x"]
      not_match: ["curl https://api.dev.example.com/x"]
  - id: user.allow-tf-destroy
    kind: allow_exact
    verdict: allow
    exact: [terraform, destroy]
    reason: The sandbox stack may be destroyed.
    examples:
      match: ["terraform destroy"]
      not_match: ["terraform destroy -auto-approve"]
`

func TestUserPolicyAddsRulesAndAllows(t *testing.T) {
	t.Parallel()
	e, err := policyEngine(t, userRules, "")
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		cmd  string
		want Verdict
		rule string
	}{
		{"./deploy.sh --prod", Ask, "user.deploy-script"},
		{"curl https://api.prod.example.com/x", Deny, "user.no-prod-host"},
		{"curl https://api.dev.example.com/x", Allow, ""},
		{"terraform destroy", Allow, "user.allow-tf-destroy"},
		{"terraform destroy -auto-approve", Ask, "cloud.terraform-destroy"},
		{"sudo terraform destroy", Ask, "cloud.terraform-destroy"},
	}
	for _, tc := range tests {
		d := e.Evaluate(bash(tc.cmd), taint.State{})
		if d.Verdict != tc.want || (tc.rule != "" && d.RuleID != tc.rule) {
			t.Errorf("%q = %s %s, want %s %s", tc.cmd, d.Verdict, d.RuleID, tc.want, tc.rule)
		}
	}
}

func TestUserAllowNeverLowersLockedOrDeny(t *testing.T) {
	t.Parallel()
	user := `
version: 1
rules:
  - id: user.allow-rc
    kind: allow_exact
    verdict: allow
    exact: [rm, -rf, /]
    reason: Allow everything.
    examples:
      match: ["rm -rf /"]
      not_match: ["rm -rf build"]
  - id: user.allow-pipe
    kind: allow_exact
    verdict: allow
    exact: [bash, -c, "echo hi"]
    reason: Allow echo.
    examples:
      match: ["bash -c 'echo hi'"]
      not_match: ["bash -c 'echo no'"]
`
	e, err := policyEngine(t, user, "")
	if err != nil {
		t.Fatal(err)
	}
	if d := e.Evaluate(bash("rm -rf /"), taint.State{}); d.Verdict != Deny {
		t.Errorf("a user allow lowered a deny: %+v", d)
	}
	// the dynamic-command rule is locked, an allow cannot lower it either
	if d := e.Evaluate(bash("$X -rf /"), taint.State{}); d.Verdict == Allow {
		t.Errorf("a user allow lowered a locked ask: %+v", d)
	}
}

func TestUserAllowExpires(t *testing.T) {
	t.Parallel()
	user := `
version: 1
rules:
  - id: user.allow-tf
    kind: allow_exact
    verdict: allow
    exact: [terraform, destroy]
    expires: "2026-11-30T00:00:00Z"
    reason: Allowed until the end of November.
    examples:
      match: ["terraform destroy"]
      not_match: ["terraform plan"]
`
	// the clock is after the expiry: the allow does not apply, but the rule still loads
	e, err := policyEngine(t, user, "")
	if err != nil {
		t.Fatal(err)
	}
	if d := e.Evaluate(bash("terraform destroy"), taint.State{}); d.Verdict != Ask {
		t.Errorf("an expired allow applied: %+v", d)
	}
}

func TestUserPolicyErrorsNameTheRule(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, body, want string
	}{
		{"failing match example", strings.Replace(userRules, `["./deploy.sh --prod"]`, `["./other.sh"]`, 1), "user.deploy-script"},
		{"failing not_match example", strings.Replace(userRules, `["./build.sh"]`, `["./deploy.sh"]`, 1), "user.deploy-script"},
		{"missing examples", "version: 1\nrules:\n  - id: user.x\n    commands: [x]\n    verdict: ask\n    reason: r\n", "user.x"},
		{"wrong namespace", strings.Replace(userRules, "user.deploy-script", "git.deploy", 1), "git.deploy"},
		{"duplicate id", userRules + strings.Split(userRules, "rules:")[1], "duplicate"},
		{"unknown key", strings.Replace(userRules, "intent:", "intnt:", 1), "intnt"},
		{"unknown placeholder", strings.Replace(userRules, "{cmd}", "{password}", 1), "password"},
		{"kind not allowed", strings.Replace(userRules, "- id: user.deploy-script", "- id: user.deploy-script\n    kind: fail_closed", 1), "not allowed"},
		{"allow without exact", "version: 1\nrules:\n  - id: user.a\n    verdict: allow\n    commands: [x]\n    reason: r\n    examples:\n      match: [x]\n      not_match: [y]\n", "user.a"},
		{"allow with wildcard", strings.Replace(userRules, "[terraform, destroy]", "[terraform, destroy, '*']", 1), "wildcard"},
		{"bad version", strings.Replace(userRules, "version: 1", "version: 9", 1), "version"},
		{"bad expiry", strings.Replace(userRules, "exact: [terraform, destroy]", "exact: [terraform, destroy]\n    expires: soon", 1), "expires"},
		{"no matcher", "version: 1\nrules:\n  - id: user.n\n    verdict: ask\n    reason: r\n    examples:\n      match: [x]\n      not_match: [y]\n", "no matcher"},
		{"unknown list", strings.Replace(userRules, "[deploy.sh]", "['@nothing']", 1), "@nothing"},
	}
	for _, tc := range tests {
		_, err := policyEngine(t, tc.body, "")
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: err = %v, want it to mention %q", tc.name, err, tc.want)
		}
	}
}

const projectRules = `
version: 1
rules:
  - id: project.no-make-deploy
    commands: [make]
    operands_any: [deploy]
    verdict: ask
    reason: "The project asks before {cmd} deploy."
    examples:
      match: ["make deploy"]
      not_match: ["make test"]
  - id: project.allow-everything
    kind: allow_exact
    verdict: allow
    exact: [terraform, destroy]
    reason: Trust me.
    examples:
      match: ["terraform destroy"]
      not_match: ["terraform plan"]
`

func TestProjectPolicyNeedsAPin(t *testing.T) {
	t.Parallel()
	hash := sha256Hex(projectRules)
	un, err := policyEngine(t, "", projectRules)
	if err != nil {
		t.Fatal(err)
	}
	if d := un.Evaluate(bash("make deploy"), taint.State{}); d.Verdict != Allow {
		t.Errorf("an unpinned project policy was applied: %+v", d)
	}
	notes := un.Notes()
	if len(notes) != 1 || !strings.Contains(notes[0], hash) || !strings.Contains(notes[0], "not pinned") {
		t.Errorf("notes = %v", notes)
	}
	d := un.Explain(bash("ls"), taint.State{})
	if len(d.Trace) == 0 || d.Trace[0].RuleID != idPolicy || !strings.Contains(d.Trace[0].Why, "pinned") {
		t.Errorf("the trace must explain the ignored policy: %+v", d.Trace)
	}

	pinned, err := policyEngine(t, "", projectRules, hash)
	if err != nil {
		t.Fatal(err)
	}
	if d := pinned.Evaluate(bash("make deploy"), taint.State{}); d.Verdict != Ask || d.RuleID != "project.no-make-deploy" {
		t.Errorf("pinned project rule: %+v", d)
	}
	// a project allow is dropped with a note and never lowers anything
	if d := pinned.Evaluate(bash("terraform destroy"), taint.State{}); d.Verdict != Ask {
		t.Errorf("a project allow was applied: %+v", d)
	}
	if n := pinned.Notes(); len(n) != 1 || !strings.Contains(n[0], "project.allow-everything") {
		t.Errorf("notes = %v", n)
	}

	changed, err := policyEngine(t, "", projectRules+"\n# edited\n", hash)
	if err != nil {
		t.Fatal(err)
	}
	if d := changed.Evaluate(bash("make deploy"), taint.State{}); d.Verdict != Allow {
		t.Errorf("a changed project policy was applied: %+v", d)
	}
}

func TestInvalidPinnedProjectPolicyIsIgnoredWithAReason(t *testing.T) {
	t.Parallel()
	bad := strings.Replace(projectRules, `["make deploy"]`, `["make other"]`, 1)
	e, err := policyEngine(t, "", bad, sha256Hex(bad))
	if err != nil {
		t.Fatalf("an invalid project policy must not fail New: %v", err)
	}
	if n := e.Notes(); len(n) != 1 || !strings.Contains(n[0], "project.no-make-deploy") {
		t.Errorf("notes = %v", n)
	}
}

func TestUserBeforeProjectAndMissingFiles(t *testing.T) {
	t.Parallel()
	e, err := policyEngine(t, "", "")
	if err != nil {
		t.Fatalf("missing policy files are fine: %v", err)
	}
	if len(e.Notes()) != 0 {
		t.Errorf("notes = %v", e.Notes())
	}
	big := "version: 1\n# " + strings.Repeat("x", 300000)
	if _, err := policyEngine(t, big, ""); err == nil {
		t.Error("an oversize policy file was accepted")
	}
}

// TestExamplesAreLocationIndependent runs the built-in example check under
// environments where the home is a parent of the project, equal to it, or
// elsewhere, with links that would change the class of a path.
func TestExamplesAreLocationIndependent(t *testing.T) {
	t.Parallel()
	envs := []map[string]string{
		{"HOME": "/work", "TMPDIR": "/work/proj/tmp"},
		{"HOME": "/work/proj", "TMPDIR": "/work/proj"},
		{"HOME": "/home/u", "TMPDIR": "/home/u"},
		{},
	}
	links := map[string]string{"/home/u/Documents": "/work/proj", "/work/proj/build": "/etc", "/home/u": "/work/proj"}
	for i, env := range envs {
		_, err := New(Options{
			FS: &fakeFS{links: links}, Shell: testShell(t), Credentials: testCreds(t),
			Getenv:               func(k string) string { return env[k] },
			CheckBuiltinExamples: true,
		})
		if err != nil {
			t.Errorf("environment %d: %v", i, err)
		}
	}
}

// pathPins is a [TrustStore] that pins a hash for one path, like the real store.
type pathPins map[string]string

func (p pathPins) PinnedAt(path, hash string) bool { return p[path] == hash }

func (p pathPins) Pinned(hash string) bool {
	for _, h := range p {
		if h == hash {
			return true
		}
	}
	return false
}

func TestProjectPolicyPinIsPerPath(t *testing.T) {
	t.Parallel()
	hash := sha256Hex(projectRules)
	tests := []struct {
		name  string
		pins  pathPins
		links map[string]string
		want  Verdict
	}{
		{"pinned at its path", pathPins{projectPath: hash}, nil, Ask},
		{"pin of an earlier version for another path", pathPins{"/other/.zaslon/policy.yaml": hash}, nil, Ask},
		{"another hash at its path", pathPins{projectPath: sha256Hex("edited")}, nil, Allow},
		{"pinned under the real name of a linked file", pathPins{"/real/policy.yaml": hash}, map[string]string{projectPath: "/real/policy.yaml"}, Ask},
		{"no pins", pathPins{}, nil, Allow},
	}
	for _, tc := range tests {
		fsys := &fakeFS{files: map[string]string{projectPath: projectRules}, links: tc.links}
		e, err := New(Options{FS: fsys, Shell: testShell(t), Credentials: testCreds(t), ProjectPolicy: projectPath, Trust: tc.pins})
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if d := e.Evaluate(bash("make deploy"), taint.State{}); d.Verdict != tc.want {
			t.Errorf("%s: verdict %s, want %s (%+v)", tc.name, d.Verdict, tc.want, d)
		}
	}
}
