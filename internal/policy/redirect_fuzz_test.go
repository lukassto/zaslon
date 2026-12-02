package policy

import (
	"strings"
	"testing"

	"github.com/lukassto/zaslon/internal/shell"
	"github.com/lukassto/zaslon/internal/taint"
)

// FuzzRedirect feeds arbitrary command text to every redirect. A rewrite must
// never panic, must be deterministic, and when it succeeds it must be one line
// of at most two plain commands (as the shell parser sees them, so a quoted
// dollar sign is fine) that the engine does not judge as deny.
func FuzzRedirect(f *testing.F) {
	for _, s := range []string{
		"rm -rf build", `rm -rf "my dir"`, "rm -rf -- -odd", `rm -r "it's"`, "rm -rf build && ls", "rm -rf $(id)", "rm -rf src/*",
		"git reset --hard", "git reset --hard HEAD", "git push --force origin feature/x", "git push -f -u origin x",
		"chmod -R 777 build", "chmod 777 777", "git clean -fd", "git checkout -- .", "rm -rf '\u202e'", "rm -rf $'a\\nb'",
	} {
		f.Add(s)
	}
	e := redirectEngine(f)
	rules := []string{ruleRm, ruleReset, rulePush, ruleChmod, "git.clean-force", "git.checkout-discard", "git.checkout-dot"}
	f.Fuzz(func(t *testing.T, cmd string) {
		for _, rule := range rules {
			rw, err := rewriteOf(e, rule, cmd)
			again, err2 := rewriteOf(e, rule, cmd)
			if (err == nil) != (err2 == nil) || rw.Command != again.Command {
				t.Fatalf("not deterministic for %q", cmd)
			}
			if err != nil {
				continue
			}
			if strings.ContainsAny(rw.Command, "\n\r") || strings.Count(rw.Command, andJoin) > 1 {
				t.Fatalf("rewrite of %q is not one short line: %q", cmd, rw.Command)
			}
			// Plain means the parser sees no substitution, no dynamic word and at
			// most two simple commands. A quoted $ or ; is literal text, not syntax.
			if an := shell.Analyze(rw.Command); an.Dynamic || an.Unparseable || len(an.Commands) > 2 {
				t.Fatalf("rewrite of %q is not plain: %q", cmd, rw.Command)
			}
			if d := e.Evaluate(bash(rw.Command), taint.State{}); d.Verdict == Deny {
				t.Fatalf("rewrite of %q is denied: %q by %s", cmd, rw.Command, d.RuleID)
			}
		}
	})
}
