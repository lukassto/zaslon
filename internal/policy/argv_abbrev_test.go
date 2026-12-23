package policy

import (
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/lukassto/zaslon/internal/longopts"
)

func abbrevStyle(valueFlags ...string) argvStyle {
	return argvStyle{valueFlags: toSet(valueFlags), abbrev: longopts.NewDefault()}
}

func flagNames(av *parsedArgv) string {
	names := make([]string, 0, len(av.flags))
	for n := range av.flags {
		names = append(names, n)
	}
	sort.Strings(names)
	return strings.Join(names, " ")
}

func TestParseArgvExpandsAbbreviations(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name  string
		line  string
		style argvStyle
		flags string
		unsur string
		pos   string
	}{
		{"unique", "git push --mirr origin", abbrevStyle(), "--mirror", "", "push origin"},
		{"unique negation", "git commit --no-verif -m x", abbrevStyle(), "--no-verify -m", "", "commit x"},
		{
			"ambiguous gives every candidate", "git push --forc origin main", abbrevStyle(),
			"--force --force-if-includes --force-with-lease", "--force --force-if-includes --force-with-lease", "push origin main",
		},
		{"exact name is kept", "git push --force origin main", abbrevStyle(), "--force", "", "push origin main"},
		{"value in the same word", "git push --receive=x origin", abbrevStyle("--receive-pack"), "--receive-pack", "", "push origin"},
		{"value in the next word", "git push --receive x origin", abbrevStyle("--receive-pack"), "--receive-pack", "", "push origin"},
		{"abbreviation of a global option is not expanded", "git --no-pa push", abbrevStyle(), "--no-pa", "", "push"},
		{"before the end of options only", "git push -- --mirr", abbrevStyle(), "--", "", "push --mirr"},
		{"tool that refuses abbreviations", "curl --insec url", abbrevStyle(), "--insec", "", "url"},
		{"no resolver reads the words as written", "git push --mirr origin", argvStyle{}, "--mirr", "", "push origin"},
		{"single dash long style is not expanded", "git push -mirr", argvStyle{singleDashLong: true, abbrev: longopts.NewDefault()}, "-mirr", "", "push"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			av := parse(t, tc.line, tc.style)
			if got := flagNames(av); got != tc.flags {
				t.Errorf("flags = %q, want %q", got, tc.flags)
			}
			var unsure []string
			for n := range av.unsure {
				unsure = append(unsure, n)
			}
			sort.Strings(unsure)
			if got := strings.Join(unsure, " "); got != tc.unsur {
				t.Errorf("unsure = %q, want %q", got, tc.unsur)
			}
			var pos []string
			for _, p := range av.pos {
				pos = append(pos, p.val)
			}
			if got := strings.Join(pos, " "); got != tc.pos {
				t.Errorf("operands = %q, want %q", got, tc.pos)
			}
		})
	}
}

func TestParseArgvAbbreviatedValue(t *testing.T) {
	t.Parallel()
	av := parse(t, "git push --receive=sh origin", abbrevStyle("--receive-pack"))
	if av.flags["--receive-pack"] != "sh" {
		t.Errorf("value = %q", av.flags["--receive-pack"])
	}
	av = parse(t, "git push --receive sh origin", abbrevStyle("--receive-pack"))
	if av.flags["--receive-pack"] != "sh" {
		t.Errorf("value = %q", av.flags["--receive-pack"])
	}
}

// An ambiguous spelling keeps the next word as an operand when one of the
// candidates takes no value, so no operand rule loses sight of it.
func TestParseArgvAmbiguousValueKeepsOperand(t *testing.T) {
	t.Parallel()
	av := parse(t, "git push --rec main", abbrevStyle("--receive-pack"))
	if got := av.pos[len(av.pos)-1].val; got != "main" {
		t.Errorf("operands = %+v", av.pos)
	}
	if av.flags["--receive-pack"] != "main" {
		t.Errorf("the value candidate did not see the word: %v", av.flags)
	}
}

// A flag that exempts a rule (flags_none) must not be satisfied by one of
// several things an abbreviation may stand for.
func TestFlagsNoneIgnoresUnsureFlags(t *testing.T) {
	t.Parallel()
	m := flagsNoneMatcher{flags: []string{"--dry-run"}}
	sure := &matchCtx{av: parse(t, "git push --dry-r origin", abbrevStyle())}
	if m.match(sure) {
		t.Error("a unique abbreviation of --dry-run must exempt")
	}
	unsure := &matchCtx{av: parse(t, "git push --d origin", abbrevStyle())}
	if !m.match(unsure) {
		t.Errorf("an ambiguous --d must not exempt, flags: %v", unsure.av.flags)
	}
	explicit := &matchCtx{av: parse(t, "git push --d --dry-run origin", abbrevStyle())}
	if m.match(explicit) {
		t.Error("an explicit --dry-run must exempt")
	}
}

// TestRuleFlagsAreInTheOptionTables keeps the option table of git complete for
// every long flag a git rule reads: a flag missing there could not be reached
// by its abbreviation.
func TestRuleFlagsAreInTheOptionTables(t *testing.T) {
	t.Parallel()
	tb, err := SourceTables()
	if err != nil {
		t.Fatal(err)
	}
	r := longopts.NewDefault()
	for _, pf := range tb.Packs {
		d := &deps{cfg: &tb.Defaults, lists: mergeLists(tb.Lists.Lists, pf.Lists)}
		for _, spec := range pf.Rules {
			if len(spec.Commands) != 1 || spec.Commands[0] != "git" || len(spec.Words) == 0 {
				continue
			}
			for _, fl := range gitRuleLongFlags(t, d, &spec) {
				args := []string{spec.Words[0], fl[:len(fl)-1]}
				got, _ := r.Session("git", args).Expand(1, args[1])
				if !slices.Contains(got, fl) {
					t.Errorf("%s: %s %s has no entry in the table of git %s", spec.ID, spec.Words[0], fl, spec.Words[0])
				}
			}
		}
	}
}

func mergeLists(a, b map[string][]string) map[string][]string {
	out := map[string][]string{}
	for _, m := range []map[string][]string{a, b} {
		for k, v := range m {
			out[k] = v
		}
	}
	return out
}

// gitRuleLongFlags returns the long flags a git rule reads.
func gitRuleLongFlags(t *testing.T, d *deps, spec *RuleSpec) []string {
	t.Helper()
	var out []string
	for _, group := range [][]string{spec.FlagsAny, spec.FlagsAll, spec.FlagsNone, spec.FlagsRepeatedAny} {
		items, err := d.expand(group)
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range items {
			if strings.HasPrefix(f, "--") && len(f) > 2 {
				out = append(out, f)
			}
		}
	}
	return out
}
