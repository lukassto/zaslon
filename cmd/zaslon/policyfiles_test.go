package main

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/lukassto/zaslon/internal/cli"
	"github.com/lukassto/zaslon/internal/config"
	"github.com/lukassto/zaslon/internal/policy"
	"github.com/lukassto/zaslon/internal/taint"
	"github.com/lukassto/zaslon/internal/trust"
)

// osTrust reads and writes the pin file on the real disk.
type osTrust struct{}

func (osTrust) ReadFile(n string) ([]byte, error) { return os.ReadFile(n) } //nolint:gosec // test helper on a temp dir

func (osTrust) WriteFile(n string, d []byte, m os.FileMode) error { return os.WriteFile(n, d, m) }

const askRule = "version: 1\nrules:\n  - id: %ID%\n    commands: [%CMD%]\n    words: [run]\n    verdict: ask\n    reason: \"%CMD% asks.\"\n" +
	"    examples:\n      match: [\"%CMD% run\"]\n      not_match: [\"%CMD% list\"]\n"

func ruleFile(id, cmd string) []byte {
	return []byte(strings.NewReplacer("%ID%", id, "%CMD%", cmd).Replace(askRule))
}

func write(t *testing.T, p string, data []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, data, 0o600); err != nil {
		t.Fatal(err)
	}
}

// TestRealPolicyLookupOnDisk runs the lookup against a real directory tree with
// real links: policy directories, a parent policy that needs its pin, and a
// parent policy that is a link to a file outside its directory.
func TestRealPolicyLookupOnDisk(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("links need rights on Windows, and the parent lookup is off there")
	}
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	home := filepath.Join(root, "home")
	tree := filepath.Join(home, "ws", "acme")
	repo := filepath.Join(tree, "repo")
	dirFile := filepath.Join(root, "rules.d", "10-a.yml")
	treeFile := filepath.Join(tree, ".zaslon", "policy.yml")
	write(t, dirFile, ruleFile("user.a", "aaa"))
	write(t, treeFile, ruleFile("user.tree", "treec"))
	outside := filepath.Join(root, "outside", "policy.yml")
	write(t, outside, ruleFile("project.out", "outc"))
	if err := os.MkdirAll(filepath.Join(home, "ws", ".zaslon"), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(home, "ws", ".zaslon", "policy.yml")); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(repo, 0o750); err != nil {
		t.Fatal(err)
	}

	cfg, err := config.Defaults()
	if err != nil {
		t.Fatal(err)
	}
	pins := trust.Open(osTrust{}, filepath.Join(root, "trust.json"))
	pinOf := func(p string) {
		t.Helper()
		data, err := os.ReadFile(p) //nolint:gosec // test file in a temp dir
		if err != nil {
			t.Fatal(err)
		}
		if _, err := pins.Pin(p, data); err != nil {
			t.Fatal(err)
		}
	}
	pinOf(outside)
	pinOf(filepath.Join(home, "ws", ".zaslon", "policy.yml"))
	in := cli.EngineInput{
		Config: cfg, Home: home, Trust: pins,
		Lookup: policy.Lookup{
			Dirs: []string{filepath.Dir(dirFile)}, ProjectDir: repo, ProjectRel: ".zaslon/policy.yml",
			Ceiling: home, TrustedTrees: []string{tree},
		},
	}

	// The tree file is not pinned yet: user rights mean the engine refuses to build.
	if _, err := newEngine(in); err == nil || !strings.Contains(err.Error(), treeFile) {
		t.Fatalf("an unpinned trusted tree file must stop the engine, got %v", err)
	}
	pinOf(treeFile)
	j, err := newEngine(in)
	if err != nil {
		t.Fatal(err)
	}
	verdict := func(cmd string) policy.Verdict {
		return j.Evaluate(policy.Call{Tool: "Bash", Command: cmd, Cwd: repo, ProjectDir: repo, Home: home}, taint.State{}).Verdict
	}
	for cmd, want := range map[string]policy.Verdict{
		"aaa run": policy.Ask, "treec run": policy.Ask, "aaa list": policy.Allow,
		"outc run": policy.Allow, // the link out of its directory is not followed
	} {
		if got := verdict(cmd); got != want {
			t.Errorf("%q = %s, want %s", cmd, got, want)
		}
	}
	files, err := inspectPolicyFiles(in)
	if err != nil {
		t.Fatal(err)
	}
	var seen []string
	for _, f := range files {
		seen = append(seen, string(f.Authority)+":"+filepath.Base(filepath.Dir(f.Path))+":"+itoa(f.Rules))
	}
	if got := strings.Join(seen, " "); got != "user:rules.d:1 trusted-tree:.zaslon:1 project:.zaslon:0" {
		t.Errorf("files = %s", got)
	}
}

func itoa(n int) string { return string(rune('0' + n)) }

// TestRealScopeFollowsRealLinks checks the scope against real symbolic links:
// a directory inside an excluded tree that is a link into the scoped tree must
// not hide the rule, and a link into the scoped tree makes the rule apply.
func TestRealScopeFollowsRealLinks(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("links need rights on Windows")
	}
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	home := filepath.Join(root, "home")
	tree := filepath.Join(home, "ws", "acme")
	sandbox := filepath.Join(home, "sandbox")
	for _, d := range []string{tree, sandbox, filepath.Join(root, "tmp")} {
		if err := os.MkdirAll(d, 0o750); err != nil {
			t.Fatal(err)
		}
	}
	back, via := filepath.Join(sandbox, "back"), filepath.Join(root, "tmp", "via")
	if err := os.Symlink(tree, back); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(tree, via); err != nil {
		t.Fatal(err)
	}
	policyFile := filepath.Join(root, "policy.yml")
	body := "version: 1\nrules:\n  - id: user.glab\n    commands: [glab]\n    words: [api]\n    verdict: ask\n    reason: glab api asks.\n" +
		"    not_applies_in: [\"~/sandbox\"]\n    examples:\n      match: [\"glab api x\"]\n      not_match: [\"glab version\"]\n" +
		"      in_cwd:\n        - cwd: ~/work\n          match: [\"glab api x\"]\n        - cwd: ~/sandbox/x\n          not_match: [\"glab api x\"]\n"
	write(t, policyFile, []byte(body))
	cfg, err := config.Defaults()
	if err != nil {
		t.Fatal(err)
	}
	j, err := newEngine(cli.EngineInput{Config: cfg, Home: home, UserPolicy: policyFile})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, cwd string
		want      policy.Verdict
	}{
		{"a link out of the excluded tree keeps the rule", back, policy.Ask},
		{"a plain directory of the excluded tree", sandbox, policy.Allow},
		{"a link from elsewhere", via, policy.Ask},
	} {
		c := policy.Call{Tool: "Bash", Command: "glab api x", Cwd: tc.cwd, ProjectDir: tc.cwd, Home: home}
		if got := j.Evaluate(c, taint.State{}).Verdict; got != tc.want {
			t.Errorf("%s: %s, want %s", tc.name, got, tc.want)
		}
	}
}
