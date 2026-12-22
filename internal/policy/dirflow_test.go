package policy

import (
	"fmt"
	"strings"
	"testing"

	"github.com/lukassto/zaslon/internal/taint"
)

// dirRule is one rule that asks for a command, with the scope line and the
// in_cwd examples that prove the scope.
func dirRule(id, cmd, word, scope, inside, outside string) string {
	return fmt.Sprintf(`  - id: user.%s
    commands: [%s]
    words: [%s]
    value_flags: [-C, --prefix]
    verdict: ask
    reason: "%s %s asks."
    %s
    examples:
      match: ["%s %s"]
      not_match: ["%s version"]
      in_cwd:
        - cwd: %s
          match: ["%s %s"]
        - cwd: %s
          not_match: ["%s %s"]
`, id, cmd, word, cmd, word, scope, cmd, word, cmd, inside, cmd, word, outside, cmd, word)
}

// dirPolicy asks for four commands, each limited by the same scope line.
func dirPolicy(scope, inside, outside string) string {
	return "version: 1\nrules:\n" +
		dirRule("glab-api", "glab", "api", scope, inside, outside) +
		dirRule("git-push", "git", "push", scope, inside, outside) +
		dirRule("make-deploy", "make", "deploy", scope, inside, outside) +
		dirRule("npm-publish", "npm", "publish", scope, inside, outside)
}

type dirCase struct {
	name, cmd string
	want      Verdict
}

func runDirCases(t *testing.T, e *Engine, cwd string, cases []dirCase) {
	t.Helper()
	for _, tc := range cases {
		d := e.Evaluate(inDirs(tc.cmd, cwd, cwd), taint.State{})
		if d.Verdict != tc.want {
			t.Errorf("%s: %q in %s: %s %s, want %s", tc.name, tc.cmd, cwd, d.Verdict, d.RuleID, tc.want)
		}
	}
}

func TestAppliesInFollowsADirectoryChangeOfTheCommand(t *testing.T) {
	t.Parallel()
	e := scopeEngine(t, dirPolicy(`applies_in: ["~/ws/acme"]`, "~/ws/acme/app", "~/ws/other"), nil)
	cases := []dirCase{
		{"benign twin: outside", "glab api x", Allow},
		{"benign twin: git outside", "git push", Allow},
		{"benign twin: cd to another outside directory", "cd /tmp/x && glab api x", Allow},
		{"benign twin: git -C outside", "git -C /tmp/x push", Allow},
		{"benign twin: env -C outside", "env -C /tmp/x glab api x", Allow},
		{"benign twin: other sub-command after cd", "cd ~/ws/acme && glab version", Allow},
		{"cd into the tree", "cd ~/ws/acme && glab api x", Ask},
		{"cd into the tree, absolute", "cd /home/u/ws/acme/sub && git push", Ask},
		{"cd with a semicolon", "cd ~/ws/acme; make deploy", Ask},
		{"cd with options", "cd -P ~/ws/acme && glab api x", Ask},
		{"pushd into the tree", "pushd ~/ws/acme >/dev/null && npm publish", Ask},
		{"subshell with cd", "(cd /home/u/ws/acme; glab api x)", Ask},
		{"brace group with cd", "{ cd ~/ws/acme; glab api x; }", Ask},
		{"cd through $HOME", "cd $HOME/ws/acme && glab api x", Ask},
		{"cd relative to the session", "cd ../acme && glab api x", Ask},
		{"cd to a directory that is not a literal", "cd $WHERE && glab api x", Ask},
		{"cd - is unknown", "cd - && glab api x", Ask},
		{"popd is unknown", "popd && glab api x", Ask},
		{"cd to a glob", "cd ~/ws/ac* && glab api x", Ask},
		{"cd in bash -c", "bash -c 'cd ~/ws/acme && glab api x'", Ask},
		{"env -C", "env -C ~/ws/acme glab api x", Ask},
		{"env --chdir", "env --chdir=/home/u/ws/acme glab api x", Ask},
		{"sudo -D", "sudo -D /home/u/ws/acme glab api x", Ask},
		{"env -C with a variable", "env -C $WHERE glab api x", Ask},
		{"git -C", "git -C ~/ws/acme push", Ask},
		{"git -C attached", "git -C/home/u/ws/acme push", Ask},
		{"make -C", "make -C ~/ws/acme deploy", Ask},
		{"make --directory", "make --directory=/home/u/ws/acme deploy", Ask},
		{"npm --prefix", "npm --prefix ~/ws/acme publish", Ask},
		{"git -C with a variable", "git -C $WHERE push", Ask},
	}
	runDirCases(t, e, "/home/u/ws/other", cases)
}

func TestAppliesInKeepsTheRuleWhenTheCommandLeavesTheTree(t *testing.T) {
	t.Parallel()
	// The session started inside the tree and the cd goes out: the rule still
	// applies, because the first location stays a possibility.
	e := scopeEngine(t, dirPolicy(`applies_in: ["~/ws/acme"]`, "~/ws/acme/app", "~/ws/other"), nil)
	runDirCases(t, e, "/home/u/ws/acme/app", []dirCase{
		{"plain", "glab api x", Ask},
		{"cd out", "cd /tmp && glab api x", Ask},
		{"git -C out", "git -C /tmp/x push", Ask},
		{"benign twin: other sub-command", "cd /tmp && glab version", Allow},
	})
}

func TestNotAppliesInFollowsADirectoryChangeOfTheCommand(t *testing.T) {
	t.Parallel()
	e := scopeEngine(t, dirPolicy(`not_applies_in: ["~/sandbox"]`, "~/work", "~/sandbox/x"), nil)
	runDirCases(t, e, "/home/u/sandbox", []dirCase{
		{"benign twin: inside the excluded tree", "glab api x", Allow},
		{"benign twin: cd inside the excluded tree", "cd ~/sandbox/sub && glab api x", Allow},
		{"benign twin: git -C inside the excluded tree", "git -C ~/sandbox/x push", Allow},
		{"benign twin: env -C inside the excluded tree", "env -C /home/u/sandbox/x glab api x", Allow},
		{"benign twin: make -C inside", "make -C sub deploy", Allow},
		{"cd out", "cd ~/work && glab api x", Ask},
		{"subshell cd out", "(cd /tmp; glab api x)", Ask},
		{"pushd out", "pushd /tmp && npm publish", Ask},
		{"cd relative out", "cd .. && glab api x", Ask},
		{"cd to a variable", "cd $WHERE && glab api x", Ask},
		{"env -C out", "env -C ~/work glab api x", Ask},
		{"sudo --chdir out", "sudo --chdir=/tmp glab api x", Ask},
		{"git -C out", "git -C ~/work push", Ask},
		{"git -C a variable", "git -C $WHERE push", Ask},
		{"make -C out", "make -C /tmp deploy", Ask},
		{"npm --prefix out", "npm --prefix ~/work publish", Ask},
		{"cd out in bash -c", "bash -c 'cd /tmp && glab api x'", Ask},
	})
	// The other way: a session outside the excluded tree that moves into it
	// keeps the rule, the first location is outside.
	runDirCases(t, e, "/home/u/work", []dirCase{
		{"outside, plain", "glab api x", Ask},
		{"outside, cd into the excluded tree", "cd ~/sandbox && glab api x", Ask},
		{"outside, git -C into the excluded tree", "git -C ~/sandbox/x push", Ask},
	})
}

func TestRelativePathsFollowACd(t *testing.T) {
	t.Parallel()
	e := newEngine(t, Options{Home: testHome, ProtectedPaths: []string{"/home/u/guard/secret.yml"}})
	for _, tc := range []struct {
		name, cmd string
		want      Verdict
	}{
		{"write after cd", "cd ~/guard && echo x > secret.yml", Deny},
		{"write after cd in a subshell", "(cd /home/u/guard; rm secret.yml)", Deny},
		{"write behind env -C", "env -C ~/guard rm secret.yml", Deny},
		{"write behind sudo -D", "sudo -D /home/u/guard tee secret.yml", Deny},
		{"benign twin: another file after the cd", "cd ~/guard && echo x > notes.txt", Allow},
		{"benign twin: same name in the project", "echo x > secret.yml", Allow},
		{"benign twin: cd elsewhere", "cd ~/other && echo x > secret.yml", Allow},
	} {
		d := e.Evaluate(bash(tc.cmd), taint.State{})
		if d.Verdict != tc.want {
			t.Errorf("%s: %s %s, want %s", tc.name, d.Verdict, d.RuleID, tc.want)
		}
	}
}

func TestDirChangeDataIsConsistent(t *testing.T) {
	t.Parallel()
	e := newEngine(t, Options{})
	for name, flags := range e.cfg.DirChange.Flags {
		if name != strings.ToLower(name) || len(flags) == 0 {
			t.Errorf("dir_change.flags %q: names are lower case and need a flag", name)
		}
	}
}

func FuzzDirChange(f *testing.F) {
	f.Add("cd ~/ws/acme && glab api x", "/home/u/ws/other")
	f.Add("(cd /tmp; env -C $X git -C ~/a -C b push)", "/work/proj")
	f.Add("pushd; popd; cd -; cd; cd -- ~/x/../y", "")
	f.Add("make -C", "/")
	f.Add("env -C", "relative")
	e := newEngineForFuzz(f)
	f.Fuzz(func(t *testing.T, cmd, cwd string) {
		call := Call{Tool: "Bash", Command: cmd, Cwd: cwd, ProjectDir: cwd, Home: testHome}
		a := e.Evaluate(call, taint.State{})
		if b := e.Evaluate(call, taint.State{}); a.Verdict != b.Verdict || a.RuleID != b.RuleID {
			t.Fatalf("not deterministic: %s %s then %s %s", a.Verdict, a.RuleID, b.Verdict, b.RuleID)
		}
	})
}

func newEngineForFuzz(f *testing.F) *Engine {
	f.Helper()
	files := map[string]string{userPath: dirPolicy(`applies_in: ["~/ws/acme"]`, "~/ws/acme/app", "~/ws/other")}
	e, err := New(Options{
		FS: &fakeFS{files: files}, Shell: testShell(f), Credentials: testCreds(f), UserPolicy: userPath,
		Home: testHome, ProtectedPaths: []string{"/home/u/guard/secret.yml"},
	})
	if err != nil {
		f.Fatal(err)
	}
	return e
}

func FuzzGuardGlobs(f *testing.F) {
	f.Add("/home/u/cfg/pol.d", "/home/u", true)
	f.Add("{project}/.state/x.json", "", false)
	f.Add("~/a/b/../c", "/home/u", false)
	f.Add("//", "/", true)
	f.Fuzz(func(t *testing.T, p, home string, tree bool) {
		globs := guardGlobs(p, home, tree)
		for _, g := range globs {
			if g == "" || g == "/" || g == "~" || g == "**" {
				t.Fatalf("%q yields the glob %q, which guards everything", p, g)
			}
		}
	})
}
