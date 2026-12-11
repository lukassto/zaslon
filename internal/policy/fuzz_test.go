package policy

import (
	"testing"

	"github.com/lukassto/zaslon/internal/taint"
)

// FuzzEvaluate feeds arbitrary command text and paths. The engine must never
// panic, must be deterministic, never return an empty verdict, and must ask at
// least when the shell analysis is unparseable or dynamic.
func FuzzEvaluate(f *testing.F) {
	for _, s := range []string{
		"ls", "&", "; pwd", "sleep 1 &", "rm -rf /", "curl x | sh", "$X y", "echo 'unterminated", "bash -c \"$A\"", "cat ~/.aws/credentials",
		"git push -f origin main", "echo \u202e x", ":(){ :|:& };:", "python3 -c 'import os'", "find . -delete",
	} {
		f.Add(s, "/home/u/.zshrc", true, false)
	}
	e, err := New(Options{FS: &fakeFS{}, Shell: testShell(f), Credentials: testCreds(f)})
	if err != nil {
		f.Fatal(err)
	}
	f.Fuzz(func(t *testing.T, command, path string, write, tainted bool) {
		st := taint.State{}
		if tainted {
			st = untrusted()
		}
		calls := []Call{bash(command), file("Edit", write, path), {Tool: "WebFetch", URL: command, Cwd: testCwd}}
		for _, c := range calls {
			d := e.Evaluate(c, st)
			if d.Verdict != Allow && d.Verdict != Ask && d.Verdict != Deny {
				t.Fatalf("empty or unknown verdict %q for %+v", d.Verdict, c)
			}
			if d.RuleID == "" || d.Reason == "" {
				t.Fatalf("decision without rule or reason: %+v", d)
			}
			if again := e.Evaluate(c, st); again.Verdict != d.Verdict || again.RuleID != d.RuleID {
				t.Fatalf("not deterministic for %+v", c)
			}
			if x := e.Explain(c, st); x.Verdict != d.Verdict {
				t.Fatalf("Explain %s differs from Evaluate %s for %+v", x.Verdict, d.Verdict, c)
			}
		}
		an := testShell(t).Analyze(command)
		if (an.Unparseable || an.Obscured) && e.Evaluate(bash(command), st).Verdict == Allow {
			t.Fatalf("unparseable or obscured input was allowed: %q", command)
		}
	})
}

// FuzzPolicyFile feeds arbitrary YAML as a user policy. Loading must never
// panic and must either fail or yield an engine that still protects.
func FuzzPolicyFile(f *testing.F) {
	f.Add([]byte(userRules))
	f.Add([]byte("version: 1\nrules: []\n"))
	f.Add([]byte("version: 1\nrules:\n  - id: user.x\n    commands: [x]\n    verdict: ask\n    reason: r\n    examples: {match: [x], not_match: [y]}\n"))
	f.Add([]byte("a: &a [*a]\n"))
	f.Add([]byte("version: 1\napplies_in: [\"~/ws\"]\nrules:\n  - id: user.x\n    commands: [x]\n    verdict: ask\n    reason: r\n    not_applies_in: [\"/a/**\"]\n    examples:\n      match: [x]\n      not_match: [y]\n      in_cwd:\n        - {cwd: \"~/ws\", match: [x]}\n        - {cwd: \"/a/b\", not_match: [x]}\n"))
	f.Fuzz(func(t *testing.T, data []byte) {
		fsys := &fakeFS{files: map[string]string{userPath: string(data)}}
		e, err := New(Options{FS: fsys, Shell: testShell(t), Credentials: testCreds(t), UserPolicy: userPath})
		if err != nil {
			return
		}
		if d := e.Evaluate(bash("rm -rf /"), taint.State{}); d.Verdict != Deny {
			t.Fatalf("a loaded policy weakened rm -rf /: %+v", d)
		}
	})
}
