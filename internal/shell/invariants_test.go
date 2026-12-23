package shell

import (
	"reflect"
	"strings"
	"testing"
	"unicode/utf8"
)

// checkInvariants verifies the safety properties that must hold for every
// input, whatever it looks like. The fuzz target and the corpus test share it.
func checkInvariants(tb testing.TB, src string, a Analysis) {
	tb.Helper()
	checkInvariantsWith(tb, sharedAnalyzer(), src, a)
}

// checkInvariantsWith is checkInvariants for the Analyzer that produced a.
func checkInvariantsWith(tb testing.TB, az *Analyzer, src string, a Analysis) {
	tb.Helper()
	lim := testLimits()
	if strings.TrimSpace(src) == "" {
		if len(a.Commands) != 0 || a.Dynamic || a.Unparseable || a.Reason != "" {
			tb.Fatalf("blank input must give an empty benign analysis, got %+v", a)
		}
		return
	}
	if a.Unparseable && !a.Dynamic {
		tb.Fatalf("unparseable input must be dynamic: %q", src)
	}
	if a.Obscured && !a.Dynamic {
		tb.Fatalf("obscured input must be dynamic: %q", src)
	}
	if len(a.Commands) > lim.MaxCommands {
		tb.Fatalf("%d commands exceed the cap", len(a.Commands))
	}
	if len(a.Reason) > lim.MaxReason || !utf8.ValidString(a.Reason) || a.Reason != strings.TrimSpace(a.Reason) {
		tb.Fatalf("bad reason %q", a.Reason)
	}
	if hasObscuring(a.Reason) {
		tb.Fatalf("reason contains an invisible or control character: %q", a.Reason)
	}
	anyDynamic := false
	for i, c := range a.Commands {
		if c.Name == "" && !c.Dynamic {
			tb.Fatalf("command %d has no name and is not dynamic: %q", i, src)
		}
		if c.Name == "" && c.Path != "" {
			tb.Fatalf("command %d has a path but no name", i)
		}
		for _, d := range c.DynamicArgs {
			if d < 0 || d >= len(c.Args) {
				tb.Fatalf("command %d: dynamic arg index %d out of range", i, d)
			}
		}
		for _, g := range c.GlobArgs {
			if g < 0 || g >= len(c.Args) {
				tb.Fatalf("command %d: glob arg index %d out of range", i, g)
			}
		}
		if len(c.Raw) > lim.MaxRaw {
			tb.Fatalf("command %d: raw text is %d bytes", i, len(c.Raw))
		}
		if c.Pipeline < 0 || c.Pipeline >= len(a.Pipelines) {
			tb.Fatalf("command %d: pipeline %d out of range", i, c.Pipeline)
		}
		anyDynamic = anyDynamic || c.Dynamic
		for _, r := range c.Redirects {
			anyDynamic = anyDynamic || r.Dynamic
		}
	}
	if anyDynamic && !a.Dynamic {
		tb.Fatalf("a dynamic command did not set Analysis.Dynamic: %q", src)
	}
	if a.Dynamic && len(a.Notes) == 0 {
		tb.Fatalf("a dynamic analysis must name its cause in a note: %q", src)
	}
	for p, idxs := range a.Pipelines {
		last := -1
		for _, idx := range idxs {
			if idx < 0 || idx >= len(a.Commands) {
				tb.Fatalf("pipeline %d lists command %d out of range", p, idx)
			}
			c := a.Commands[idx]
			if c.Pipeline != p || c.Position < last {
				tb.Fatalf("pipeline %d is inconsistent at command %d", p, idx)
			}
			last = c.Position
		}
	}
	if again := az.Analyze(src); !reflect.DeepEqual(a, again) {
		tb.Fatalf("analysis is not deterministic for %q", src)
	}
}
