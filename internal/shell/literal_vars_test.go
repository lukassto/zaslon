package shell

import (
	"strings"
	"testing"
)

// paths lists the resolved command paths, with "?" for one that is unknown.
func paths(a Analysis) string {
	var out []string
	for _, c := range a.Commands {
		if c.Dynamic {
			out = append(out, "?")
		} else {
			out = append(out, c.Path)
		}
	}
	return strings.Join(out, " ")
}

func TestLiteralVariablesResolveInCommandPosition(t *testing.T) {
	tests := []struct {
		name string
		src  string
		want string
	}{
		{"plain literal", "S=/opt/tools; $S/run arg", "/opt/tools/run"},
		{"quoted use", `Z=/opt/zaslon; "$Z" run`, "/opt/zaslon"},
		{"after cd and wrapper", "cd x; S=/opt/tools; nice -n 5 $S/make", "/opt/tools/make"},
		{"and list", "S=/opt/tools && $S/run", "/opt/tools/run"},
		{"newline", "S=/opt/tools\n$S/run", "/opt/tools/run"},
		{"single quoted", "S='/opt/tools'; $S/run", "/opt/tools/run"},
		{"double quoted with space", `S="/opt/my tools"; "$S"/run`, "/opt/my tools/run"},
		{"chained with and", "cd x && S=/opt/tools && $S/run", "/opt/tools/run"},
		{"chain with a redirect", "cd x && S=/opt/tools && cat a > $S/out", "cat"},
		{"background assignment does not leak", "S=/a; S=/etc & $S/x", "/a/x"},
		{"later assignment in the chain wins", "S=/a && S=/opt/tools && $S/run", "/opt/tools/run"},
		{"home prefix", "S=$HOME/bin; $S/run", "~/bin/run"},
		{"braced quoted home prefix", `S="${HOME}/bin"; $S/run`, "~/bin/run"},
		{"tilde", "S=~/bin; $S/run", "~/bin/run"},
		{"value is a command", "C=ls; $C", "ls"},
		{"function body assignment does not leak into a later literal", "f(){ S=/b; }; S=/a; $S/x", "/a/x"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a := analyze(tt.src)
			checkInvariants(t, tt.src, a)
			if a.Dynamic {
				t.Fatalf("%q must resolve, notes %v", tt.src, a.Notes)
			}
			if got := paths(a); !strings.HasSuffix(got, tt.want) {
				t.Errorf("paths %q, want suffix %q", got, tt.want)
			}
		})
	}
}

func TestLiteralVariablesThatStayUnknown(t *testing.T) {
	tests := []struct{ name, src string }{
		{"in a subshell", "(S=/a); $S/x"},
		{"chain ends before the use", "cd x && S=/a && true; $S/x"},
		{"or ends the certainty", "true && S=/a || S=/b; $S/x"},
		{"chain assignment before eval of unknown text", `cd x && S=/a && eval "$Q"; $S/x`},
		{"assigned only when the left side succeeds", "cd x && S=/a; $S/x"},
		{"after or", "false || S=/a; $S/x"},

		{"in a loop", "for i in 1 2; do S=/a$i; done; $S/x"},
		{"in an if", "if true; then S=/a; fi; $S/x"},
		{"in a pipeline stage", "echo | S=/a; $S/x"},
		{"command substitution value", "S=$(pwd); $S/x"},
		{"read", "S=/a; read S; $S/x"},
		{"glob value", "S='/a/*'; $S/x"},
		{"unknown home use in the middle", "S=/a/$HOME; $S/x"},
		{"home touched first", "HOME=$X; S=$HOME/b; $S/x"},
		{"eval of unknown text", `S=/a; eval "$X"; $S/x`},
		{"source", "S=/a; source f; $S/x"},
		{"reassigned from unknown", "S=/a; S=$X; $S/x"},
		{"printf -v attached", "S=/a; printf -vS %s $X; $S/x"},
		{"arithmetic assignment", "S=/a; (( S = 3 )); $S/x"},
		{"arithmetic expansion", "S=/a; echo $(( S += 1 )); $S/x"},
		{"let", "S=/a; let S++; $S/x"},
		{"default assigns", "S=; : ${S:=/etc}; $S/x"},
		{"function call", "S=/a; f(){ S=/b; }; f; $S/x"},
		{"function call forgets everything", "S=/a; f(){ eval \"$X\"; }; f; $S/x"},
		{"debug trap", "S=/a; trap 'S=/b' DEBUG; $S/x"},
		{"coproc", "S=/a; coproc S { :; }; $S/x"},
		{"wait -p", "S=/a; wait -p S; $S/x"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a := analyze(tt.src)
			checkInvariants(t, tt.src, a)
			if !a.Dynamic {
				t.Errorf("%q must stay dynamic, got %q", tt.src, paths(a))
			}
		})
	}
}

func TestExitTrapKeepsLiteralVariables(t *testing.T) {
	a := analyze("S=/a; trap 'rm -f /tmp/x' EXIT; $S/x")
	if a.Dynamic || !strings.HasSuffix(paths(a), "/a/x") {
		t.Errorf("an EXIT trap runs after the line: %q dynamic=%v", paths(a), a.Dynamic)
	}
}

func TestAssignmentAfterUnknownEvalInChainResolves(t *testing.T) {
	a := analyze(`cd x && eval "$Q" && S=/opt/tools && $S/run`)
	last := a.Commands[len(a.Commands)-1]
	if last.Dynamic || last.Path != "/opt/tools/run" {
		t.Errorf("the assignment runs after the eval, so the command is known: %+v", last)
	}
}

func TestDynamicRedirectNamesItsCause(t *testing.T) {
	a := analyze("cat a > $UNKNOWN/out")
	if !a.Dynamic || a.RedirectNote == "" || len(a.Notes) == 0 {
		t.Errorf("an unknown redirect target must be dynamic and named: %+v", a)
	}
}

func TestAssignmentValuesAreFilledIn(t *testing.T) {
	tests := []struct {
		name, src, assign, unknown string
	}{
		{"known part is filled in", "P=/tmp/x; PATH=$P:$PATH; ls", "PATH=/tmp/x:$PATH", ""},
		{"quoted form keeps its quotes", `P=/tmp; PATH="$P/bin:$PATH" ls`, `PATH="/tmp/bin:$PATH"`, ""},
		{"appended entry", "P=/tmp/x; PATH=$PATH:$P ls", "PATH=$PATH:/tmp/x", ""},
		{"unknown entry is named", "PATH=$Q:$PATH ls", "PATH=$Q:$PATH", "PATH"},
		{"unknown entry after a literal", "P=/opt/t; PATH=$P:$X:$PATH ls", "PATH=/opt/t:$X:$PATH", "PATH"},
		{"substitution is unknown", "PATH=$(pwd)/bin:$PATH ls", "PATH=$(pwd)/bin:$PATH", "PATH"},
		{"home, pwd and tmpdir are read by name", "PATH=$HOME/bin:$PWD/x:$TMPDIR/y:$PATH ls", "PATH=$HOME/bin:$PWD/x:$TMPDIR/y:$PATH", ""},
		{"own old value only", "PYTHONPATH=$PYTHONPATH:src ls", "PYTHONPATH=$PYTHONPATH:src", ""},
		{"export argument", "export PATH=$Q:$PATH", "PATH=$Q:$PATH", "PATH"},
		{"bare assignment", "PATH=$Q:$PATH; ls", "PATH=$Q:$PATH", "PATH"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a := analyze(tt.src)
			checkInvariants(t, tt.src, a)
			found, unknown := false, false
			for _, c := range a.Commands {
				for _, as := range c.Assigns {
					found = found || as == tt.assign
				}
				for _, arg := range c.Args {
					found = found || arg == tt.assign
				}
				for _, n := range c.UnknownAssigns {
					unknown = unknown || n == tt.unknown
				}
				if tt.unknown == "" && len(c.UnknownAssigns) > 0 {
					t.Errorf("no unknown entry expected, got %v", c.UnknownAssigns)
				}
			}
			if !found {
				t.Errorf("%q: want the assignment %q in %+v", tt.src, tt.assign, a.Commands)
			}
			if tt.unknown != "" && !unknown {
				t.Errorf("%q: want %s in UnknownAssigns", tt.src, tt.unknown)
			}
		})
	}
}
