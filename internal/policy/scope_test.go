package policy

import (
	"strings"
	"testing"

	"github.com/lukassto/zaslon/internal/taint"
)

// scopedRules asks for `glab api` inside the Acme tree only.
const scopedRules = `
version: 1
rules:
  - id: user.glab-api
    commands: [glab]
    words: [api]
    verdict: ask
    reason: "glab api uses the admin token."
    applies_in: ["~/ws/acme"]
    examples:
      match: ["glab api /projects"]
      not_match: ["glab version"]
      in_cwd:
        - cwd: ~/ws/acme/app
          match: ["glab api /projects"]
          not_match: ["glab version"]
        - cwd: ~/ws/other
          not_match: ["glab api /projects"]
`

func scopeEngine(t *testing.T, body string, links map[string]string) *Engine {
	t.Helper()
	files := map[string]string{userPath: body}
	e, err := New(Options{
		FS: &fakeFS{files: files, links: links}, Shell: testShell(t), Credentials: testCreds(t), UserPolicy: userPath,
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return e
}

func inDirs(cmd, cwd, project string) Call {
	return Call{Tool: "Bash", Command: cmd, Cwd: cwd, ProjectDir: project, Home: testHome}
}

func TestAppliesInGoldenCases(t *testing.T) {
	t.Parallel()
	e := scopeEngine(t, scopedRules, nil)
	const api, tree = "glab api /projects", "/home/u/ws/acme"
	tests := []struct {
		name         string
		cmd          string
		cwd, project string
		want         Verdict
	}{
		{"match: cwd inside the tree", api, tree + "/app", tree + "/app", Ask},
		{"match: the tree itself", api, tree, tree, Ask},
		{"match: only the project dir inside", api, "/tmp", tree, Ask},
		{"match: only the cwd inside", api, tree + "/x", "/work/other", Ask},
		{"match: project dir unknown", api, tree + "/app", "", Ask},
		{"match: cwd unknown, project inside", api, "", tree, Ask},
		{"no match: both outside", api, "/home/u/ws/other", "/home/u/ws/other", Allow},
		{"no match: a sibling with the same prefix", api, tree + "-old", tree + "-old", Allow},
		{"no match: cwd outside, project unknown", api, "/home/u/ws/other", "", Allow},
		{"benign twin: inside, other sub-command", "glab version", tree + "/app", tree + "/app", Allow},
		{"benign twin: outside, other sub-command", "glab version", "/tmp", "/tmp", Allow},
		{"unknown location applies", api, "", "", Ask},
		{"a relative cwd is unknown and applies", api, "app", "", Ask},
	}
	for _, tc := range tests {
		d := e.Evaluate(inDirs(tc.cmd, tc.cwd, tc.project), taint.State{})
		if d.Verdict != tc.want {
			t.Errorf("%s: %s %s, want %s", tc.name, d.Verdict, d.RuleID, tc.want)
		}
	}
}

func TestNotAppliesInLeavesTheRuleOutOnlyWhenEverythingIsExcluded(t *testing.T) {
	t.Parallel()
	body := strings.Replace(scopedRules, `applies_in: ["~/ws/acme"]`, `not_applies_in: ["~/sandbox", "/srv/play"]`, 1)
	body = strings.Replace(body, "~/ws/acme/app", "~/work", 1)
	body = strings.Replace(body, "~/ws/other", "~/sandbox/x", 1)
	e := scopeEngine(t, body, nil)
	const api = "glab api /projects"
	tests := []struct {
		name         string
		cwd, project string
		want         Verdict
	}{
		{"match: outside the excluded trees", "/home/u/work", "/home/u/work", Ask},
		{"no match: both inside one excluded tree", "/home/u/sandbox/x", "/home/u/sandbox", Allow},
		{"no match: inside two different excluded trees", "/home/u/sandbox/x", "/srv/play/y", Allow},
		{"match: project elsewhere keeps the rule", "/home/u/sandbox/x", "/home/u/work", Ask},
		{"match: cwd elsewhere keeps the rule", "/home/u/work", "/home/u/sandbox", Ask},
		{"no match: cwd unknown, project excluded", "", "/home/u/sandbox", Allow},
		{"match: nothing known", "", "", Ask},
		{"match: the sibling prefix is not excluded", "/home/u/sandbox2", "/home/u/sandbox2", Ask},
	}
	for _, tc := range tests {
		if d := e.Evaluate(inDirs(api, tc.cwd, tc.project), taint.State{}); d.Verdict != tc.want {
			t.Errorf("%s: %s, want %s", tc.name, d.Verdict, tc.want)
		}
	}
}

func TestFileScopeAndRuleScopeBothHold(t *testing.T) {
	t.Parallel()
	body := `
version: 1
applies_in: ["~/ws"]
rules:
  - id: user.deep
    commands: [glab]
    words: [api]
    verdict: ask
    reason: "glab api asks."
    not_applies_in: ["~/ws/quiet"]
    examples:
      match: ["glab api x"]
      not_match: ["glab version"]
      in_cwd:
        - cwd: ~/ws/loud
          match: ["glab api x"]
        - cwd: ~/ws/quiet
          not_match: ["glab api x"]
  - id: user.plain
    commands: [glab]
    words: [mr]
    verdict: ask
    reason: "glab mr asks."
    examples:
      match: ["glab mr list"]
      not_match: ["glab version"]
      in_cwd:
        - cwd: ~/ws/a
          match: ["glab mr list"]
        - cwd: ~/elsewhere
          not_match: ["glab mr list"]
`
	e := scopeEngine(t, body, nil)
	tests := []struct {
		cmd, cwd string
		want     Verdict
	}{
		{"glab api x", "/home/u/ws/loud", Ask},
		{"glab api x", "/home/u/ws/quiet", Allow}, // the rule scope excludes it
		{"glab api x", "/home/u/other", Allow},    // the file scope does not reach it
		{"glab mr list", "/home/u/ws/a", Ask},     // the file scope alone
		{"glab mr list", "/home/u/elsewhere", Allow},
		{"glab version", "/home/u/ws/a", Allow},
	}
	for _, tc := range tests {
		if d := e.Evaluate(inDirs(tc.cmd, tc.cwd, tc.cwd), taint.State{}); d.Verdict != tc.want {
			t.Errorf("%q in %s = %s %s, want %s", tc.cmd, tc.cwd, d.Verdict, d.RuleID, tc.want)
		}
	}
}

func TestScopeLoadErrors(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, body, want string
	}{
		{"no in_cwd at all", cutInCwd(scopedRules), "never exercise"},
		{"nothing inside", strings.Replace(scopedRules, "          match: [\"glab api /projects\"]\n", "", 1), "never exercise"},
		{"nothing outside", strings.SplitN(scopedRules, "        - cwd: ~/ws/other", 2)[0], "never exercise"},
		{"an outside example inside the scope fails as an example", strings.Replace(scopedRules, "~/ws/other", "~/ws/acme/lib", 1), "matches"},
		{"outside example that never matches the shape", strings.Replace(scopedRules, `not_match: ["glab api /projects"]`, `not_match: ["glab nothing"]`, 1), "never exercise"},
		{"match example outside the scope", strings.Replace(scopedRules, "- cwd: ~/ws/acme/app\n          match", "- cwd: ~/ws/other\n          match", 1), "does not match"},
		{"not_match example inside the scope", strings.Replace(scopedRules, "- cwd: ~/ws/other\n          not_match", "- cwd: ~/ws/acme\n          not_match", 1), "matches"},
		{"relative glob", strings.Replace(scopedRules, `"~/ws/acme"`, `"ws/acme"`, 1), "applies_in"},
		{"malformed glob", strings.Replace(scopedRules, `"~/ws/acme"`, `"~/ws/[acme"`, 1), "malformed"},
		{"parent step in a glob", strings.Replace(scopedRules, `"~/ws/acme"`, `"~/ws/../acme/.."`, 1), ""},
		{"relative cwd", strings.Replace(scopedRules, "cwd: ~/ws/other", "cwd: ws/other", 1), "in_cwd"},
		{"empty cwd", strings.Replace(scopedRules, "cwd: ~/ws/other", `cwd: ""`, 1), "in_cwd"},
		{"group without examples", strings.Replace(scopedRules, "          not_match: [\"glab api /projects\"]\n", "", 1), "no examples"},
		{"null entry", strings.Replace(scopedRules, `["~/ws/acme"]`, `["~/ws/acme", ~]`, 1), "empty"},
		{"file scope that is never exercised", "version: 1\napplies_in: [\"~/ws\"]\n" + strings.Replace(cutInCwd(scopedRules), "    applies_in: [\"~/ws/acme\"]\n", "", 1)[len("\nversion: 1\n"):], "never exercise"},
	}
	for _, tc := range tests {
		files := map[string]string{userPath: tc.body}
		_, err := New(Options{FS: &fakeFS{files: files}, Shell: testShell(t), Credentials: testCreds(t), UserPolicy: userPath})
		if tc.want == "" {
			continue // cleaned away to the root, which is a valid tree
		}
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: err = %v, want it to mention %q", tc.name, err, tc.want)
		}
	}
}

// cutInCwd removes the in_cwd groups of scopedRules.
func cutInCwd(s string) string { return strings.SplitN(s, "      in_cwd:", 2)[0] }

func TestBuiltInRulesIgnoreAScopeInAPolicyFile(t *testing.T) {
	t.Parallel()
	body := `
version: 1
applies_in: ["/nowhere"]
not_applies_in: ["~"]
rules:
  - id: user.allow-destroy
    verdict: allow
    exact: [terraform, destroy]
    reason: Sandbox stack.
    examples:
      match: ["terraform destroy"]
      not_match: ["terraform plan"]
      in_cwd:
        - cwd: /nowhere/x
          match: ["terraform destroy"]
        - cwd: /home/u/y
          not_match: ["terraform destroy"]
  - id: user.allow-rm-root
    verdict: allow
    exact: [rm, -rf, /]
    reason: Everything.
    examples:
      match: ["rm -rf /"]
      not_match: ["rm -rf build"]
      in_cwd:
        - cwd: /nowhere/x
          match: ["rm -rf /"]
        - cwd: /home/u/y
          not_match: ["rm -rf /"]
`
	e := scopeEngine(t, body, nil)
	// The scope only ever hides the rules of this file. Built-in rules fire in
	// every directory, and a scoped allow neither lowers a deny nor a locked rule.
	tests := []struct {
		name, cmd, cwd string
		want           Verdict
		rule           string
	}{
		{"builtin ask outside the scope", "terraform destroy -auto-approve", "/home/u/y", Ask, "cloud.terraform-destroy"},
		{"builtin ask inside the scope", "terraform destroy -auto-approve", "/nowhere/x", Ask, "cloud.terraform-destroy"},
		{"builtin deny outside the scope", "rm -rf /", "/home/u/y", Deny, ""},
		{"scoped allow does not lower a deny inside", "rm -rf /", "/nowhere/x", Deny, ""},
		{"locked rule outside", "$X -rf /", "/home/u/y", Ask, ""},
		{"locked rule inside", "$X -rf /", "/nowhere/x", Ask, ""},
		{"the scoped allow works inside", "terraform destroy", "/nowhere/x", Allow, "user.allow-destroy"},
		{"the scoped allow is silent outside", "terraform destroy", "/home/u/y", Ask, "cloud.terraform-destroy"},
	}
	for _, tc := range tests {
		d := e.Evaluate(inDirs(tc.cmd, tc.cwd, tc.cwd), taint.State{})
		if d.Verdict != tc.want || (tc.rule != "" && d.RuleID != tc.rule) {
			t.Errorf("%s: %s %s, want %s %s", tc.name, d.Verdict, d.RuleID, tc.want, tc.rule)
		}
	}
}

func TestAPackRuleCannotCarryAScope(t *testing.T) {
	t.Parallel()
	b, err := newBaseEngine(Options{FS: &fakeFS{}, Shell: testShell(t), Credentials: testCreds(t)})
	if err != nil {
		t.Fatal(err)
	}
	ld := &ruleLoader{base: b.engine, reg: b.opts.Registry, seen: map[string]struct{}{}}
	spec := &RuleSpec{ID: "git.x", Verdict: Ask, Reason: "r", Commands: []string{"x"}, AppliesIn: []string{"/a"}}
	_, err = ld.build(b.deps, spec, "git.")
	if err == nil || !strings.Contains(err.Error(), "policy files only") {
		t.Errorf("err = %v", err)
	}
}

func TestScopeFollowsLinksOnTheStrictSide(t *testing.T) {
	t.Parallel()
	const tree = "/home/u/ws/acme"
	links := map[string]string{
		"/tmp/via":               tree,                   // a link into the tree
		tree + "/out":            "/srv/elsewhere",       // a link out of the tree
		"/home/u/sandbox/back":   tree + "/app",          // a link out of an excluded tree
		"/home/u/lnk":            "/srv/real",            // the fixed part of a glob is a link
		"/home/u/sandbox/inside": "/home/u/sandbox/deep", // a link that stays in the excluded tree
		"/home/u/sandbox/deep":   "/home/u/sandbox/deep", // (self link, resolves to itself)
		"/home/u/ws/acme/self":   "/home/u/ws/acme/aa",   // a link inside the tree
	}
	e := scopeEngine(t, scopedRules, links)
	api := "glab api /projects"
	for _, tc := range []struct {
		name, cwd string
		want      Verdict
	}{
		{"a link into the tree", "/tmp/via", Ask},
		{"a link that leaves the tree is still lexically inside", tree + "/out", Ask},
		{"a plain outside directory", "/tmp/plain", Allow},
	} {
		if d := e.Evaluate(inDirs(api, tc.cwd, tc.cwd), taint.State{}); d.Verdict != tc.want {
			t.Errorf("applies_in, %s: %s, want %s", tc.name, d.Verdict, tc.want)
		}
	}

	excl := strings.Replace(scopedRules, `applies_in: ["~/ws/acme"]`, `not_applies_in: ["~/sandbox", "~/lnk/app"]`, 1)
	excl = strings.Replace(excl, "~/ws/acme/app", "~/work", 1)
	excl = strings.Replace(excl, "~/ws/other", "~/sandbox/x", 1)
	e = scopeEngine(t, excl, links)
	for _, tc := range []struct {
		name, cwd string
		want      Verdict
	}{
		// Lexically inside the excluded tree, really inside the Acme tree:
		// a link must not hide the rule.
		{"a link out of an excluded tree", "/home/u/sandbox/back", Ask},
		{"a directory inside the excluded tree", "/home/u/sandbox/x", Allow},
		// The glob names the tree through a link, the real directory is the same tree.
		{"the fixed part of a glob is resolved", "/srv/real/app/src", Allow},
		{"outside", "/home/u/work", Ask},
	} {
		if d := e.Evaluate(inDirs(api, tc.cwd, tc.cwd), taint.State{}); d.Verdict != tc.want {
			t.Errorf("not_applies_in, %s: %s, want %s", tc.name, d.Verdict, tc.want)
		}
	}
}

func TestScopeWithoutHomeIsStrict(t *testing.T) {
	t.Parallel()
	e := scopeEngine(t, scopedRules, nil)
	c := Call{Tool: "Bash", Command: "glab api /projects", Cwd: "/tmp/x", ProjectDir: "/tmp/x"} // no Home
	if d := e.Evaluate(c, taint.State{}); d.Verdict != Ask {
		t.Errorf("a ~ glob without a home hid the rule: %+v", d)
	}
	excl := strings.Replace(scopedRules, `applies_in: ["~/ws/acme"]`, `not_applies_in: ["~/sandbox"]`, 1)
	excl = strings.Replace(excl, "~/ws/acme/app", "~/work", 1)
	excl = strings.Replace(excl, "~/ws/other", "~/sandbox/x", 1)
	e = scopeEngine(t, excl, nil)
	c.Cwd, c.ProjectDir = "/home/u/sandbox", "/home/u/sandbox"
	if d := e.Evaluate(c, taint.State{}); d.Verdict != Ask {
		t.Errorf("an exclusion that cannot be compared hid the rule: %+v", d)
	}
}

func TestScopeOfFileTools(t *testing.T) {
	t.Parallel()
	body := `
version: 1
rules:
  - id: user.guarded-file
    tools: [Write]
    paths_any: ["**/NOTES.md"]
    access: write
    verdict: ask
    reason: "Instruction file."
    applies_in: ["~/ws/acme"]
    examples:
      match: ["Write:/work/NOTES.md"]
      not_match: ["Write:/work/README.md"]
      in_cwd:
        - cwd: ~/ws/acme
          match: ["Write:/work/NOTES.md"]
        - cwd: ~/ws/other
          not_match: ["Write:/work/NOTES.md"]
`
	e := scopeEngine(t, body, nil)
	in := Call{Tool: "Write", Paths: []string{"/x/NOTES.md"}, Write: true, Cwd: "/home/u/ws/acme/a", ProjectDir: "/home/u/ws/acme", Home: testHome}
	out := in
	out.Cwd, out.ProjectDir = "/tmp", "/tmp"
	if d := e.Evaluate(in, taint.State{}); d.Verdict != Ask {
		t.Errorf("inside: %+v", d)
	}
	if d := e.Evaluate(out, taint.State{}); d.Verdict == Ask && d.RuleID == "user.guarded-file" {
		t.Errorf("outside: %+v", d)
	}
}

func FuzzScope(f *testing.F) {
	f.Add("~/ws/acme", "/home/u/ws/acme/app", "/home/u/ws/acme")
	f.Add("/a/**/b", "", "")
	f.Add("~/[x", "/tmp", "relative")
	f.Fuzz(func(t *testing.T, pattern, cwd, project string) {
		sc, err := scopeOf([]string{pattern}, []string{pattern})
		if err != nil || sc == nil {
			return
		}
		env := &pathEnv{home: testHome, cwd: cwd, project: project, fs: &fakeFS{}, maxPath: 1024}
		got := sc.applies(env)
		if got != sc.applies(env) {
			t.Fatal("not deterministic")
		}
		if cwd == "" && project == "" && !got {
			t.Fatal("an unknown location must apply")
		}
	})
}
