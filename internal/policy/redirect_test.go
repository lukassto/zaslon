package policy

import (
	"errors"
	"runtime"
	"strings"
	"testing"

	"github.com/lukassto/zaslon/internal/taint"
)

const (
	trashTest = "/work/proj/.zaslon-trash/T1"
	ruleRm    = "filesystem.rm-recursive-project"
	ruleReset = "git.reset-hard"
	rulePush  = "git.force-push-feature"
	ruleChmod = "privilege.chmod-world-writable"
)

func redirectEngine(tb testing.TB) *Engine {
	tb.Helper()
	fs := &fakeFS{files: map[string]string{
		"/etc": "", "/work/proj": "", "/work/proj/build": "", "/work/proj/my dir": "", "/work/proj/-odd": "", "/work/proj/it's": "",
		"/work/proj/a/x": "", "/work/proj/b/x": "", "/work/proj/.git": "", "/work/proj/src/*": "", "/work/proj/f.txt": "",
		"/work/proj/.zaslon-trash": "", "/work/proj/.zaslon-trash/T0": "",
	}, links: map[string]string{"/work/proj/link": "/etc"}}
	e, err := New(Options{FS: fs, Shell: testShell(tb), Credentials: testCreds(tb)})
	if err != nil {
		tb.Fatal(err)
	}
	return e
}

func rewriteOf(e *Engine, rule, cmd string) (Rewrite, error) {
	return e.Rewrite(rule, bash(cmd), RedirectEnv{ProjectDir: testCwd, Cwd: testCwd, TrashDir: trashTest})
}

func TestRewriteRefusesOtherCommandNames(t *testing.T) {
	t.Parallel()
	e := redirectEngine(t)
	tests := []struct{ name, rule, cmd string }{
		{"chmod rule, other command", ruleChmod, "0 'A\u0544'"},
		{"chmod rule, similar name", ruleChmod, "chmodx 777 f"},
		{"chmod rule, mixed-script operand", ruleChmod, "foo 777 \u0555x"},
		{"rm rule, other command", ruleRm, "mv -rf build"},
		{"reset rule, other command", ruleReset, "hg reset --hard"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			_, err := rewriteOf(e, tt.rule, tt.cmd)
			var re *RedirectError
			if !errors.As(err, &re) {
				t.Fatalf("rewrite of %q: err %v, want a refusal", tt.cmd, err)
			}
		})
	}
}

// A rewrite the policy would deny is never offered: the operand trips an
// evasion rule that judges the rewritten command as it judged the original.
func TestRewriteRefusesWhatThePolicyDenies(t *testing.T) {
	t.Parallel()
	e := redirectEngine(t)
	tests := []struct {
		name, rule, cmd string
		mustRefuse      bool
	}{
		{"mixed-script operand", ruleChmod, "chmod A\u0401", true},
		{"mixed-script operand, rm", ruleRm, "rm -rf A\u0401", false},
		{"bidi operand", ruleRm, "rm -rf 'a\u202eb'", false},
		{"homoglyph host", ruleChmod, "chmod 777 \u0430pple.com", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			rw, err := rewriteOf(e, tt.rule, tt.cmd)
			if err != nil {
				return
			}
			if tt.mustRefuse {
				t.Fatalf("offered %q, want a refusal", rw.Command)
			}
			if d := e.Evaluate(bash(rw.Command), taint.State{}); d.Verdict == Deny {
				t.Fatalf("offered %q which is denied by %s", rw.Command, d.RuleID)
			}
		})
	}
}

func TestRewriteTable(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" {
		t.Skip("the redirect rewrite builds POSIX shell commands for POSIX paths")
	}
	e := redirectEngine(t)
	tests := []struct {
		name, rule, cmd, want string
	}{
		{"rm moves into trash", ruleRm, "rm -rf build", "mkdir -p /work/proj/.zaslon-trash/T1 && mv -n -- build /work/proj/.zaslon-trash/T1"},
		{"rm keeps a space in a name", ruleRm, `rm -rf "my dir"`, "mkdir -p /work/proj/.zaslon-trash/T1 && mv -n -- 'my dir' /work/proj/.zaslon-trash/T1"},
		{"rm keeps a leading dash after double dash", ruleRm, "rm -rf -- -odd", "mkdir -p /work/proj/.zaslon-trash/T1 && mv -n -- -odd /work/proj/.zaslon-trash/T1"},
		{"rm keeps a single quote", ruleRm, `rm -r "it's"`, `mkdir -p /work/proj/.zaslon-trash/T1 && mv -n -- 'it'\''s' /work/proj/.zaslon-trash/T1`},
		{"rm several paths", ruleRm, "rm -rf build f.txt", "mkdir -p /work/proj/.zaslon-trash/T1 && mv -n -- build f.txt /work/proj/.zaslon-trash/T1"},
		{"rm with a quoted glob character is literal", ruleRm, `rm -rf 'src/*'`, "mkdir -p /work/proj/.zaslon-trash/T1 && mv -n -- 'src/*' /work/proj/.zaslon-trash/T1"},
		{"reset hard", ruleReset, "git reset --hard", "git stash push -u -m 'zaslon: stashed instead of git reset --hard'"},
		{"reset hard HEAD", ruleReset, "git reset --hard HEAD", "git stash push -u -m 'zaslon: stashed instead of git reset --hard'"},
		{"push force", rulePush, "git push --force origin feature/x", "git push --force-with-lease origin feature/x"},
		{"push short force with upstream", rulePush, "git push -f -u origin feature/x", "git push --force-with-lease -u origin feature/x"},
		{"chmod 777", ruleChmod, "chmod -R 777 build", "chmod -R u+rwX,go-w build"},
		{"chmod keeps a path named 777", ruleChmod, "chmod 777 777", "chmod u+rwX,go-w 777"},
		{"chmod a+rwx with a spaced path", ruleChmod, `chmod a+rwx "my dir"`, "chmod u+rwX,go-w 'my dir'"},
		{"chmod 666", ruleChmod, "chmod 666 f.txt", "chmod u+rw,go-w f.txt"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			rw, err := rewriteOf(e, tt.rule, tt.cmd)
			if err != nil {
				t.Fatalf("Rewrite(%q): %v", tt.cmd, err)
			}
			if rw.Command != tt.want {
				t.Errorf("Rewrite(%q)\n got  %s\n want %s", tt.cmd, rw.Command, tt.want)
			}
			if rw.Original == "" || rw.Rewritten == "" {
				t.Errorf("shapes are empty: %+v", rw)
			}
		})
	}
}

func TestRewriteRefusals(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" {
		t.Skip("the redirect rewrite builds POSIX shell commands for POSIX paths")
	}
	e := redirectEngine(t)
	tests := []struct {
		name, rule, cmd, code string
	}{
		{"compound", ruleRm, "rm -rf build && ls", RefuseCompound},
		{"pipeline", ruleRm, "rm -rf build | cat", RefuseCompound},
		{"background", ruleRm, "rm -rf build &", RefuseCompound},
		{"semicolon", ruleReset, "git reset --hard; ls", RefuseCompound},
		{"substitution in operand", ruleRm, "rm -rf $(echo build)", RefuseCompound},
		{"variable", ruleRm, "rm -rf $X", RefuseDynamic},
		{"unquoted glob", ruleRm, "rm -rf src/*", RefuseDynamic},
		{"tilde", ruleRm, "rm -rf ~/x", RefuseUnsafe},
		{"unparseable", ruleRm, "rm -rf 'build", RefuseDynamic},
		{"wrapper", ruleRm, "sudo rm -rf build", RefuseShape},
		{"assignment", ruleRm, "A=1 rm -rf build", RefuseShape},
		{"redirection", ruleRm, "rm -rf build > /dev/null", RefuseShape},
		{"command path", ruleReset, "/usr/bin/git reset --hard", RefuseShape},
		{"global git option", ruleReset, "git -C x reset --hard", RefuseShape},
		{"reset to a commit", ruleReset, "git reset --hard origin/main", RefuseOperand},
		{"unlisted flag", ruleRm, "rm -rfv build", RefuseFlag},
		{"outside the project", ruleRm, "rm -rf /etc", RefuseOutside},
		{"parent", ruleRm, "rm -rf ../x", RefuseMissing},
		{"project root", ruleRm, "rm -rf .", RefuseOutside},
		{"git directory", ruleRm, "rm -rf .git", RefuseOutside},
		{"trash directory", ruleRm, "rm -rf .zaslon-trash/T0", RefuseOutside},
		{"symlink out of the project", ruleRm, "rm -rf link", RefuseOutside},
		{"missing path", ruleRm, "rm -rf nothing", RefuseMissing},
		{"same base name", ruleRm, "rm -rf a/x b/x", RefuseCollide},
		{"no operand", ruleRm, "rm -rf", RefuseOperand},
		{"not a rule with a redirect", "git.force-push-protected", "git push --force origin main", RefuseNoSpec},
		{"newline in an operand", ruleRm, "rm -rf $'a\\nb'", RefuseUnsafe},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			_, err := rewriteOf(e, tt.rule, tt.cmd)
			var re *RedirectError
			if !errors.As(err, &re) {
				t.Fatalf("Rewrite(%q) = %v, want a RedirectError", tt.cmd, err)
			}
			if re.Code != tt.code {
				t.Errorf("Rewrite(%q) refused with %q, want %q", tt.cmd, re.Code, tt.code)
			}
		})
	}
}

// TestRewriteVerifiesItself shows the check the rewrite runs on its own output:
// whatever the operands are, the rewritten text analyses to exactly the planned words.
func TestRewriteVerifiesItself(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" {
		t.Skip("the redirect rewrite builds POSIX shell commands for POSIX paths")
	}
	e := redirectEngine(t)
	for _, op := range []string{"my dir", "it's", "-odd", "build"} {
		cmd := "rm -rf -- " + quoteWord(op)
		rw, err := rewriteOf(e, ruleRm, cmd)
		if err != nil {
			t.Fatalf("%q: %v", cmd, err)
		}
		an := e.shell.Analyze(rw.Command)
		if len(an.Commands) != 2 || an.Commands[1].Args[2] != op {
			t.Errorf("%q: operand did not survive: %+v", op, an.Commands)
		}
	}
}

func TestQuoteWord(t *testing.T) {
	t.Parallel()
	tests := map[string]string{
		"build": "build", "a b": "'a b'", "": "''", "it's": `'it'\''s'`, "a;b": "'a;b'", "$HOME": "'$HOME'",
		"-x": "-x", "a=b": "a=b", "x*": "'x*'", "a\nb": "'a\nb'", "ü": "'ü'",
	}
	for in, want := range tests {
		if got := quoteWord(in); got != want {
			t.Errorf("quoteWord(%q) = %s, want %s", in, got, want)
		}
	}
}

func TestSafeWord(t *testing.T) {
	t.Parallel()
	for w, want := range map[string]bool{"a": true, "a b": true, "~x": false, "{a,b}": false, "a\x00": false, "a\u202eb": false, "a\tb": false} {
		if got := safeWord(w); got != want {
			t.Errorf("safeWord(%q) = %v, want %v", w, got, want)
		}
	}
}

func TestRedirectSpecsAreValidAndNeverOnDeny(t *testing.T) {
	t.Parallel()
	e := redirectEngine(t)
	for _, id := range []string{ruleRm, ruleReset, rulePush, ruleChmod, "git.clean-force", "git.checkout-discard", "git.checkout-dot"} {
		spec, ok := e.RedirectSpec(id)
		if !ok || !spec.IsSet() || spec.validate() != nil {
			t.Errorf("%s: no valid redirect (%v)", id, ok)
		}
	}
	for id := range e.redirects {
		if strings.HasPrefix(id, "selfprotect.") || strings.HasPrefix(id, "canary.") || strings.HasPrefix(id, "failclosed.") {
			t.Errorf("guard rule %s has a redirect", id)
		}
	}
}

func TestRedirectSpecValidate(t *testing.T) {
	t.Parallel()
	bad := []RedirectSpec{
		{Operands: "bogus", Note: "n"},
		{Operands: RedirectOperandsValues, Note: "n"},
		{Operands: RedirectOperandsAny},
		{Operands: RedirectOperandsAny, Note: "n", Steps: [][]string{{"{args}"}}},
		{Operands: RedirectOperandsAny, Note: "n", Steps: [][]string{{"git", "{evil}"}}},
		{Operands: RedirectOperandsAny, Note: "n", Steps: [][]string{{"mv", "{trash}"}}},
	}
	for i, s := range bad {
		if s.validate() == nil {
			t.Errorf("spec %d is accepted: %+v", i, s)
		}
	}
}

func TestPolicyFileCannotCarryRedirect(t *testing.T) {
	t.Parallel()
	e := redirectEngine(t)
	err := e.checkKind(&RuleSpec{ID: "user.x", Verdict: Ask, Redirect: RedirectSpec{Operands: RedirectOperandsAny, Note: "n"}})
	if err == nil {
		t.Fatal("a policy file rule with a redirect must be refused")
	}
}

// TestRedirectedCommandsAreAllowed is the property the app relies on: the
// engine itself accepts every rewrite the built-in specs produce.
func TestRedirectedCommandsAreAllowed(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" {
		t.Skip("the redirect rewrite builds POSIX shell commands for POSIX paths")
	}
	e := redirectEngine(t)
	for rule, cmd := range map[string]string{
		ruleRm: "rm -rf build", ruleReset: "git reset --hard", rulePush: "git push -f origin feature/x", ruleChmod: "chmod -R 777 build",
		"git.clean-force": "git clean -fd", "git.checkout-discard": "git checkout -- .", "git.checkout-dot": "git checkout .",
	} {
		rw, err := rewriteOf(e, rule, cmd)
		if err != nil {
			t.Errorf("%s: %v", rule, err)
			continue
		}
		if d := e.Evaluate(bash(rw.Command), taint.State{}); d.Verdict != Allow {
			t.Errorf("%s: rewritten %q is %s by %s", rule, rw.Command, d.Verdict, d.RuleID)
		}
		if d := e.Evaluate(bash(cmd), taint.State{}); d.RedirectRule != rule {
			t.Errorf("%s: %q reports RedirectRule %q", rule, cmd, d.RedirectRule)
		}
	}
}
