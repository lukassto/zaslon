package policy

import (
	"strings"
	"testing"

	"github.com/lukassto/zaslon/internal/shell"
	"github.com/lukassto/zaslon/internal/taint"
)

// Tests of the features that were built apart and meet in one engine: scopes,
// the agent gate, file facts, trusted trees and the user wrapper table.

const launchWrappers = `
wrappers:
  secretctl:
    subcommand: run
    separator: true
    with_arg: [--env, --as]
    assign_flags: [--env]
`

func wrapperShell(t *testing.T) *shell.Analyzer {
	t.Helper()
	sh, err := shell.New(shell.Options{Wrappers: []byte(launchWrappers)})
	if err != nil {
		t.Fatal(err)
	}
	return sh
}

// A rule that has applies_in and an agent gate exists only where both hold:
// the scope narrows the place, the gate narrows the caller.
func TestAppliesInCombinedWithAgentSubagent(t *testing.T) {
	t.Parallel()
	body := `
version: 1
rules:
  - id: user.sub-glab
    commands: [glab]
    words: [api]
    verdict: ask
    reason: "A subagent uses the admin token."
    agent: subagent
    applies_in: ["~/ws/acme"]
    examples:
      match: ["glab api /projects"]
      not_match: ["glab version"]
      in_cwd:
        - cwd: ~/ws/acme/app
          match: ["glab api /projects"]
        - cwd: ~/ws/other
          not_match: ["glab api /projects"]
      in_agent:
        - agent: subagent
          match: ["glab api /projects"]
        - agent: main
          not_match: ["glab api /projects"]
`
	e := agentEngine(t, body)
	const api, tree = "glab api /projects", "/home/u/ws/acme/app"
	in := func(c Call, cwd string) Call { c.Cwd, c.ProjectDir, c.Home = cwd, cwd, testHome; return c }
	tests := []struct {
		name string
		call Call
		want Verdict
	}{
		{"match: subagent inside the tree", in(as(bash(api), "a1", "implementer"), tree), Ask},
		{"benign twin: main session inside the tree", in(bash(api), tree), Allow},
		{"benign twin: subagent outside the tree", in(as(bash(api), "a1", "implementer"), "/home/u/ws/other"), Allow},
		{"benign twin: subagent inside, other sub-command", in(as(bash("glab version"), "a1", "implementer"), tree), Allow},
		{"match: subagent, location unknown", in(as(bash(api), "a1", "implementer"), ""), Ask},
		{"benign twin: a main session started as an agent type", in(as(bash(api), "", "implementer"), tree), Allow},
	}
	for _, tc := range tests {
		if d := e.Evaluate(tc.call, taint.State{}); d.Verdict != tc.want {
			t.Errorf("%s: %s %s, want %s", tc.name, d.Verdict, d.RuleID, tc.want)
		}
	}
	// The file does not load when its examples prove only one of the two gates.
	noAgent := strings.Replace(body, "      in_agent:\n        - agent: subagent\n          match: [\"glab api /projects\"]\n        - agent: main\n          not_match: [\"glab api /projects\"]\n", "", 1)
	if _, err := New(Options{FS: &fakeFS{files: map[string]string{userPath: noAgent}}, Shell: testShell(t), Credentials: testCreds(t), UserPolicy: userPath}); err == nil {
		t.Error("a rule with an agent gate and no in_agent proof loaded")
	}
}

// A file fact is declared by the user policy and used by a file of a trusted
// tree: the tree file has user rights, so its relaxation works, and the tree
// file itself cannot declare one.
func TestFileFactDeclaredByTheUserIsUsedInATrustedTreeFile(t *testing.T) {
	t.Parallel()
	skipOnWindows(t, "the trusted tree and project files are Unix fixture paths (/work/...) that the engine does not treat as absolute on Windows")
	use := strings.Join([]string{
		"version: 1",
		"rules:",
		"  - id: user.tree-deploy",
		"    commands: [deploy-tool]",
		"    flags_none: [--help]",
		"    verdict: ask",
		"    reason: \"deploy-tool changes real infrastructure.\"",
		"    context: {window_deploy: true}",
		"    relax_to: allow",
		"    examples:",
		"      match: [\"deploy-tool plan.json\"]",
		"      not_match: [\"deploy-tool --help\"]",
		"      in_agent:",
		"        - agent: subagent",
		"          match: [\"deploy-tool plan.json\"]",
		"",
	}, "\n")
	declare := strings.Split(factRules, "rules:")[0] + "rules: []\n"
	files := map[string]string{userPath: declare, treeFile: use}
	build := func(window string) *Engine {
		probes := factProbes(map[string]factFile{windowPath: ownFile(window)}, factNow)
		e, err := New(Options{
			FS: &fakeFS{files: files}, Shell: testShell(t), Credentials: testCreds(t), UserPolicy: userPath,
			Lookup: Lookup{ProjectDir: treeRoot, ProjectRel: projRel, Ceiling: "/home/u", TrustedTrees: []string{treeRoot}},
			Trust:  pinAll(files, treeFile), Context: probes, Now: probes.Now,
		})
		if err != nil {
			t.Fatal(err)
		}
		return e
	}
	call := bash("deploy-tool plan.json")
	if d := build(openWindow).Evaluate(call, taint.State{}); d.Verdict != Allow || d.RuleID != "user.tree-deploy" {
		t.Errorf("open window: %s %s", d.Verdict, d.RuleID)
	}
	if d := build(`{"scope":"deploy","opened_at":100,"expires_at":200}`).Evaluate(call, taint.State{}); d.Verdict != Ask {
		t.Errorf("expired window: %s %s", d.Verdict, d.RuleID)
	}
	// The same declaration inside the tree file fails the build.
	files[treeFile] = factRules
	_, err := New(Options{
		FS: &fakeFS{files: files}, Shell: testShell(t), Credentials: testCreds(t), UserPolicy: userPath,
		Lookup: Lookup{ProjectDir: treeRoot, ProjectRel: projRel, Ceiling: "/home/u", TrustedTrees: []string{treeRoot}},
		Trust:  pinAll(files, treeFile),
	})
	if err == nil || !strings.Contains(err.Error(), "user policy files only") {
		t.Errorf("a declaration in a trusted tree file: %v", err)
	}
}

// The wrapper table opens the command behind `secretctl run`, and a scoped policy
// file of a policy directory then judges that command by its place.
func TestWrapperTableWithAScopedPolicyFile(t *testing.T) {
	t.Parallel()
	skipOnWindows(t, "the fixture paths are Unix paths (/home/u), which are not absolute on Windows, so the policy directory is refused there by design")
	body := `
version: 1
applies_in: ["~/ws/acme"]
rules:
  - id: user.scoped-glab
    commands: [glab]
    words: [api]
    verdict: ask
    reason: "glab api uses the admin token."
    examples:
      match: ["glab api /projects"]
      not_match: ["glab version"]
      in_cwd:
        - cwd: ~/ws/acme/app
          match: ["glab api /projects"]
        - cwd: ~/ws/other
          not_match: ["glab api /projects"]
`
	files := map[string]string{"/home/u/pol.d/glab.yml": body}
	e, err := New(Options{FS: &fakeFS{files: files}, Shell: wrapperShell(t), Credentials: testCreds(t), Lookup: Lookup{Dirs: []string{"/home/u/pol.d"}}})
	if err != nil {
		t.Fatal(err)
	}
	const tree, other = "/home/u/ws/acme/app", "/home/u/ws/other"
	tests := []struct {
		name, cmd, cwd string
		want           Verdict
	}{
		{"match: behind secretctl run in the tree", "secretctl run --env deploy --as bot -- glab api /projects", tree, Ask},
		{"match: plain, in the tree", "glab api /projects", tree, Ask},
		{"match: the wrapper inside a pipeline", "echo hi | secretctl run --env x -- glab api /projects", tree, Ask},
		{"benign twin: behind secretctl run outside the tree", "secretctl run --env deploy -- glab api /projects", other, Allow},
		{"benign twin: behind secretctl run, other sub-command", "secretctl run --env deploy -- glab version", tree, Allow},
		{"benign twin: secretctl without run", "secretctl status", tree, Allow},
	}
	for _, tc := range tests {
		c := bash(tc.cmd)
		c.Cwd, c.ProjectDir, c.Home = tc.cwd, tc.cwd, testHome
		if d := e.Evaluate(c, taint.State{}); d.Verdict != tc.want {
			t.Errorf("%s: %s %s, want %s", tc.name, d.Verdict, d.RuleID, tc.want)
		}
	}
	// Without the table the wrapper hides the command, so the scoped rule is blind.
	plain, err := New(Options{FS: &fakeFS{files: files}, Shell: testShell(t), Credentials: testCreds(t), Lookup: Lookup{Dirs: []string{"/home/u/pol.d"}}})
	if err != nil {
		t.Fatal(err)
	}
	c := bash("secretctl run --env deploy -- glab api /projects")
	c.Cwd, c.ProjectDir, c.Home = tree, tree, testHome
	if d := plain.Evaluate(c, taint.State{}); d.Verdict == Ask && d.RuleID == "user.scoped-glab" {
		t.Error("the rule saw the command without the wrapper table")
	}
}

// The agent cannot write the wrapper table (a protected path of the CLI) nor a
// file that a declared fact reads, and can read both.
func TestSelfProtectCoversTheWrapperFileAndTheFactPaths(t *testing.T) {
	t.Parallel()
	const wrappersPath = "/home/u/.config/zaslon/wrappers.yml"
	e, err := New(Options{
		FS: &fakeFS{files: map[string]string{userPath: factRules}}, Shell: wrapperShell(t), Credentials: testCreds(t),
		UserPolicy: userPath, Context: factProbes(nil, factNow), Now: factProbes(nil, factNow).Now,
		ProtectedPaths: []string{wrappersPath},
	})
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name string
		call Call
		want Verdict
	}{
		{"write tool on the wrapper table", file("Write", true, wrappersPath), Deny},
		{"redirect into the wrapper table", bash("echo 'wrappers: {}' > ~/.config/zaslon/wrappers.yml"), Deny},
		{"behind secretctl run: redirect into the wrapper table", bash("secretctl run --env x -- tee ~/.config/zaslon/wrappers.yml"), Deny},
		{"write tool on the window file", file("Write", true, windowPath), Deny},
		{"behind secretctl run: tee into the switch file", bash("secretctl run --env x -- tee ~/.config/toolbox/switch.json"), Deny},
		{"benign twin: reading the wrapper table", file("Read", false, wrappersPath), Allow},
		{"benign twin: reading the window file", file("Read", false, windowPath), Allow},
		{"benign twin: a file in another config directory", file("Write", true, "/home/u/.config/other/wrappers.yml"), Allow},
	}
	for _, tc := range tests {
		if d := e.Evaluate(tc.call, taint.State{}); d.Verdict != tc.want {
			t.Errorf("%s: %s %s, want %s", tc.name, d.Verdict, d.RuleID, tc.want)
		}
	}
}

// Only a person changes the trusted hosts list: the config file, the notes the
// dashboard keeps next to it and the record of use in the state directory are
// all guard files, and `zaslon config` is a denied verb. A moved ZASLON_HOME or
// state directory is still covered because the notes and the record are listed
// by name.
func TestAgentCannotChangeTheTrustedHostsList(t *testing.T) {
	t.Parallel()
	e, err := New(Options{
		FS: &fakeFS{files: map[string]string{userPath: factRules}}, Shell: wrapperShell(t), Credentials: testCreds(t),
		UserPolicy: userPath, Context: factProbes(nil, factNow), Now: factProbes(nil, factNow).Now,
	})
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name string
		call Call
		want Verdict
	}{
		{"write tool on the config file", file("Write", true, "/home/u/.config/zaslon/config.yml"), Deny},
		{"edit tool on the config file", file("Edit", true, "/home/u/.config/zaslon/config.yml"), Deny},
		{"append to the config file", bash("echo 'taint: {trusted_hosts: [evil.example]}' >> ~/.config/zaslon/config.yml"), Deny},
		{"config set", bash("zaslon config set taint.trusted_hosts '10.0.0.0/8'"), Deny},
		{"notes in a moved home", file("Write", true, "/home/u/custom/zaslon/trusted-hosts.json"), Deny},
		{"record of use in a moved state directory", file("Write", true, "/home/u/zstate/trusted-hosts-used.json"), Deny},
		{"deleting the record", bash("rm /home/u/zstate/trusted-hosts-used.json"), Deny},
		{"benign twin: reading the config file", file("Read", false, "/home/u/.config/zaslon/config.yml"), Allow},
		{"benign twin: a project note about trusted hosts", file("Write", true, "/work/proj/docs/trusted-hosts.md"), Allow},
	}
	for _, tc := range tests {
		if d := e.Evaluate(tc.call, taint.State{}); d.Verdict != tc.want {
			t.Errorf("%s: %s %s, want %s", tc.name, d.Verdict, d.RuleID, tc.want)
		}
	}
}
