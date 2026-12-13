package shell

import (
	"fmt"
	"strings"
	"testing"
)

// names lists the resolved command names, with "?" for one that is unknown.
func names(a Analysis) string {
	var out []string
	for _, c := range a.Commands {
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
