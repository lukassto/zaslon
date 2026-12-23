package shell

import (
	"fmt"
	"strings"
	"testing"
)

// names lists the resolved command names, with "?" for one that is unknown.
func names(a Analysis) string {
	var out []string
	for _, c := range realCommands(a) {
		if c.Dynamic {
			out = append(out, "?")
		} else {
			out = append(out, c.Name)
		}
	}
	return strings.Join(out, " ")
}

func TestForLoopWordsAreResolved(t *testing.T) {
	tests := []struct {
		name    string
		src     string
		want    string
		dynamic bool
	}{
		{"literal words bind the variable", "for c in ls pwd; do $c; done", "ls pwd", false},
		{"brace words", "for c in {ls,pwd}; do $c; done", "ls pwd", false},
		{"quoted variable", `for c in ls pwd; do "$c" -l; done`, "ls pwd", false},
		{"redirect target", "for f in a b; do echo hi > /tmp/o/$f; done", "echo echo", false},
		{"variable word", "L=ls; for c in $L pwd; do $c; done", "ls pwd", false},
		{"unknown word", "for c in $X pwd; do $c; done", "?", true},
		{"glob word", "for c in *.sh; do $c; done", "?", true},
		{"command substitution word", "for c in $(ls); do $c; done", "ls ?", true},
		{"no word list", "for c; do $c; done", "?", true},
		{"substitution in the body sees each value", "for c in ls pwd; do echo $($c); done", "ls echo pwd echo", false},
		{"variable is unknown after the loop", "for c in ls; do :; done; $c", ": ?", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a := analyze(tt.src)
			checkInvariants(t, tt.src, a)
			if got := names(a); got != tt.want {
				t.Errorf("commands %q, want %q", got, tt.want)
			}
			if a.Dynamic != tt.dynamic {
				t.Errorf("dynamic = %v, want %v", a.Dynamic, tt.dynamic)
			}
		})
	}
}

func TestForLoopUnrollingIsBounded(t *testing.T) {
	lim := testLimits()
	words := strings.Repeat("ls ", lim.MaxLoopWords+1)
	a := analyze(fmt.Sprintf("for c in %s; do $c; done", words))
	if !a.Dynamic {
		t.Errorf("a list over max_loop_words must keep the variable unknown: %q", names(a))
	}
	nested := "for a in 1 2 3 4 5 6 7 8 9 10 11 12 13 14 15 16; do for b in 1 2 3 4 5 6 7 8 9 10 11 12 13 14 15 16; do for c in 1 2 3 4 5 6 7 8 9 10 11 12 13 14 15 16; do $c; done; done; done"
	if a := analyze(nested); len(a.Commands) > lim.MaxCommands {
		t.Errorf("%d commands, over the cap", len(a.Commands))
	}
}

func TestForLoopOverRootedGlobBindsThePattern(t *testing.T) {
	tests := []struct {
		name, src string
		want      string // name and arguments of the last command, "" when its argument stays dynamic
		glob      bool
	}{
		{"quoted variable over a home glob", `for f in ~/.ssh/id_*; do cat "$f"; done`, "cat ~/.ssh/id_*", true},
		{"unquoted variable over an absolute glob", "for f in /etc/*.conf; do head $f; done", "head /etc/*.conf", true},
		{"literal and glob words", `for f in /a/b /c/*; do cat "$f"; done`, "cat /c/*", true},
		{"relative glob stays unknown", `for f in src/*.ts; do tsc "$f"; done`, "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a := analyze(tt.src)
			checkInvariants(t, tt.src, a)
			last := a.Commands[len(a.Commands)-1]
			if tt.want == "" {
				if len(last.DynamicArgs) == 0 {
					t.Errorf("args %q should stay dynamic", last.Args)
				}
				return
			}
			if got := last.Name + " " + strings.Join(last.Args, " "); got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
			if (len(last.GlobArgs) > 0) != tt.glob || len(last.DynamicArgs) > 0 {
				t.Errorf("glob args %v, dynamic args %v", last.GlobArgs, last.DynamicArgs)
			}
		})
	}
}

func TestForLoopGlobVariable(t *testing.T) {
	tests := []struct {
		name, src string
		dynamic   bool
	}{
		{"a command word from a glob stays unknown", "for c in /opt/bin/*; do $c; done", true},
		{"an operator on the value is unknown", `for f in /c/*; do cat "${f%.txt}"; done`, false},
		{"an append to the value is unknown", `for f in /c/*; do f+=x; cat "$f"; done`, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a := analyze(tt.src)
			checkInvariants(t, tt.src, a)
			if a.Dynamic != tt.dynamic {
				t.Errorf("dynamic = %v, want %v (%q)", a.Dynamic, tt.dynamic, names(a))
			}
			if !tt.dynamic {
				last := a.Commands[len(a.Commands)-1]
				if len(last.DynamicArgs) == 0 {
					t.Errorf("args %q should be dynamic", last.Args)
				}
			}
		})
	}
}
