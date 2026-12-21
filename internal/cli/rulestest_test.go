package cli

import (
	"errors"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/lukassto/zaslon/internal/policy"
)

// fakeChecker reports one passing rule, one with a failed example and one
// load error per source, in the order of the sources.
func fakeChecker(seen *[]string) RuleChecker {
	return func(in RuleCheckInput) ([]policy.RuleReport, error) {
		out := make([]policy.RuleReport, 0, len(in.Sources))
		for _, s := range in.Sources {
			*seen = append(*seen, s.Path)
			out = append(out, policy.RuleReport{File: s.Path, ID: "user.ok", Examples: []policy.ExampleResult{
				{Kind: policy.ExampleMatch, Input: "a", Pass: true}, {Kind: policy.ExampleNotMatch, Input: "b", Pass: true},
			}})
		}
		return out, nil
	}
}

func TestRulesAllPass(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" {
		t.Skip("the harness fakes a POSIX host (slash paths, mode bits, GOOS linux)")
	}
	h := newHarness(t)
	var seen []string
	h.env.Rules = fakeChecker(&seen)
	h.fs.files["/packs/a.yml"] = []byte("x")
	h.fs.files["/packs/b.yaml"] = []byte("x")
	h.fs.files["/packs/notes.txt"] = []byte("x")
	if code := h.run("test", "--rules", "/packs"); code != ExitOK {
		t.Fatalf("exit %d\n%s%s", code, h.out, h.errb)
	}
	h.mustContain("stdout", h.out.String(), "PASS user.ok (2 examples)", "2 rules, 0 failed")
	if len(seen) != 2 {
		t.Errorf("sources = %v, want the two rule files", seen)
	}
}

func TestRulesSingleFileFailures(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.fs.files["/p.yml"] = []byte("x")
	h.env.Rules = func(RuleCheckInput) ([]policy.RuleReport, error) {
		return []policy.RuleReport{
			{ID: "user.bad", Examples: []policy.ExampleResult{
				{Kind: policy.ExampleMatch, Input: "m", Pass: false}, {Kind: policy.ExampleNotMatch, Input: "n", Pass: false},
			}},
			{ID: "user.noex", Err: errors.New("needs one match and one not_match example")},
		}, nil
	}
	if code := h.run("test", "--rules", "/p.yml"); code != ExitFail {
		t.Fatalf("exit %d, want 1\n%s%s", code, h.out, h.errb)
	}
	h.mustContain("stdout", h.out.String(), "FAIL user.bad (2 of 2 examples failed)",
		"match example does not match: m", "not_match example matches: n", "FAIL user.noex: needs one", "2 rules, 2 failed")
}

func TestRulesUsageErrors(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.env.Rules = fakeChecker(new([]string))
	h.fs.files["/empty/readme.txt"] = []byte("x")
	for name, args := range map[string][]string{
		"extra operand":   {"test", "--rules", "/p.yml", "corpus.jsonl"},
		"directory empty": {"test", "--rules", "/empty"},
	} {
		if code := h.run(args...); code != ExitUsage {
			t.Errorf("%s: exit %d, want 2", name, code)
		}
	}
}

// The examples run with the user wrapper table, like the hook, so a rule for
// the command behind a wrapper can be checked with `zaslon test --rules`.
func TestRulesCheckerGetsTheWrapperTable(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" {
		t.Skip("the harness fakes a POSIX host (slash paths, mode bits, GOOS linux)")
	}
	h := newHarness(t)
	var got []byte
	h.env.Rules = func(in RuleCheckInput) ([]policy.RuleReport, error) {
		got = in.Wrappers
		return nil, nil
	}
	h.fs.files[filepath.Join(h.env.Platform.ConfigDir, "zaslon", "wrappers.yml")] = []byte(wrappersTable)
	h.fs.files["/packs/a.yml"] = []byte("x")
	h.run("test", "--rules", "/packs")
	if string(got) != wrappersTable {
		t.Errorf("the checker got %q, want the wrapper table", got)
	}
}
