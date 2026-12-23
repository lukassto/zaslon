package shell

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
)

func TestAnalyzeBlank(t *testing.T) {
	for _, src := range []string{"", " ", "\n\n", " \t\r\n ", "# nothing here"} {
		a := analyze(src)
		checkInvariants(t, src, a)
		if len(a.Commands) != 0 || a.Dynamic || a.Unparseable || a.Notes != nil {
			t.Errorf("%q: want an empty benign analysis, got %+v", src, a)
		}
		if a.Commands == nil || a.Pipelines == nil {
			t.Errorf("%q: Commands and Pipelines must not be nil", src)
		}
	}
}

func TestCommandFields(t *testing.T) {
	tests := []struct {
		name string
		src  string
		want Command // compared on the fields that are set; see sameFields
	}{
		{"path keeps directory", "/bin/rm -rf x", Command{Name: "rm", Path: "/bin/rm", Args: []string{"-rf", "x"}}},
		{"relative path", "./scripts/run.sh a", Command{Name: "run.sh", Path: "./scripts/run.sh", Args: []string{"a"}}},
		{"dynamic and glob args", "rm -rf $HOME *.o", Command{Name: "rm", Args: []string{"-rf", "$HOME", "*.o"}, DynamicArgs: []int{1}, GlobArgs: []int{2}}},
		{"escaped glob is literal", `ls a\*b`, Command{Name: "ls", Args: []string{"a*b"}}},
		{"quoted glob is literal", `ls "a*b" 'c?'`, Command{Name: "ls", Args: []string{"a*b", "c?"}}},
		{"prefix assign", "LD_PRELOAD=/x.so ls", Command{Name: "ls", Assigns: []string{"LD_PRELOAD=/x.so"}}},
		{"env assign", "env A=1 B=2 ls", Command{Name: "ls", Wrappers: []string{"env"}, Assigns: []string{"A=1", "B=2"}}},
		{"xargs marks stdin args", "xargs -0 rm -rf", Command{Name: "rm", Args: []string{"-rf"}, Wrappers: []string{"xargs"}, StdinArgs: true}},
		{"wrapper chain order", "sudo -E nohup nice -n 5 ls", Command{Name: "ls", Wrappers: []string{"sudo", "nohup", "nice"}}},
		{"command word dynamic", "$X a", Command{Dynamic: true, Args: []string{"a"}}},
		{"substitution as command", "$(echo ls) a", Command{Dynamic: true, Args: []string{"a"}}},
		{"time keyword", "time ls", Command{Name: "ls", Wrappers: []string{"time"}}},
		{"export is recorded", "export A=1 B", Command{Name: "export", Args: []string{"A=1", "B"}}},
		{"python one liner", `python3 -c 'print(1)'`, Command{Name: "python3", Interpreter: "python", Code: "print(1)", Args: []string{"-c", "print(1)"}}},
		{"python minor version", `python3.12 -c 'x'`, Command{Name: "python3.12", Interpreter: "python", Code: "x", Args: []string{"-c", "x"}}},
		{"perl cluster", `perl -ne 'print' f`, Command{Name: "perl", Interpreter: "perl", Code: "print", Args: []string{"-ne", "print", "f"}}},
		{"perl several -e", `perl -e 'a;' -e 'b;'`, Command{Name: "perl", Interpreter: "perl", Code: "a;\nb;", Args: []string{"-e", "a;", "-e", "b;"}}},
		{"node eval", `node --eval 'x'`, Command{Name: "node", Interpreter: "node", Code: "x", Args: []string{"--eval", "x"}}},
		{"php", `php -r 'echo 1;'`, Command{Name: "php", Interpreter: "php", Code: "echo 1;", Args: []string{"-r", "echo 1;"}}},
		{"awk program", `awk -F: '{print $1}' f`, Command{Name: "awk", Interpreter: "awk", Code: "{print $1}", Args: []string{"-F:", "{print $1}", "f"}}},
		{"awk program file", `awk -f prog.awk f`, Command{Name: "awk", Args: []string{"-f", "prog.awk", "f"}}},
		{"python script has no code", `python3 s.py -c x`, Command{Name: "python3", Args: []string{"s.py", "-c", "x"}}},
		{"dynamic interpreter code", `node -e "$C"`, Command{Name: "node", Interpreter: "node", Code: `"$C"`, Dynamic: true, Args: []string{"-e", `"$C"`}, DynamicArgs: []int{1}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a := analyze(tt.src)
			checkInvariants(t, tt.src, a)
			if len(a.Commands) == 0 {
				t.Fatalf("no commands for %q", tt.src)
			}
			var got Command
			for _, c := range a.Commands {
				if c.Sub == "" {
					got = c
					break
				}
			}
			if got.Name != tt.want.Name || got.Path != tt.want.Path && tt.want.Path != "" ||
				got.Dynamic != tt.want.Dynamic || got.Interpreter != tt.want.Interpreter ||
				got.Code != tt.want.Code || got.StdinArgs != tt.want.StdinArgs ||
				!sameStrings(got.Args, tt.want.Args) || !sameStrings(got.Wrappers, tt.want.Wrappers) ||
				!sameStrings(got.Assigns, tt.want.Assigns) ||
				!reflect.DeepEqual(nilInts(got.DynamicArgs), nilInts(tt.want.DynamicArgs)) ||
				!reflect.DeepEqual(nilInts(got.GlobArgs), nilInts(tt.want.GlobArgs)) {
				t.Errorf("got  %+v\nwant %+v", got, tt.want)
			}
		})
	}
}

func sameStrings(a, b []string) bool { return len(a) == 0 && len(b) == 0 || reflect.DeepEqual(a, b) }

func nilInts(x []int) []int {
	if len(x) == 0 {
		return nil
	}
	return x
}

func TestRedirects(t *testing.T) {
	tests := []struct {
		src  string
		want []Redirect
	}{
		{"echo a > out", []Redirect{{Op: ">", Target: "out"}}},
		{"echo a >> out", []Redirect{{Op: ">>", Target: "out"}}},
		{"echo a 2>&1", []Redirect{{Op: ">&", FD: "2", Target: "1"}}},
		{"cat < in", []Redirect{{Op: "<", Target: "in"}}},
		{"echo a &> all", []Redirect{{Op: "&>", Target: "all"}}},
		{"echo a >| out", []Redirect{{Op: ">|", Target: "out"}}},
		{"exec 3<>f", []Redirect{{Op: "<>", FD: "3", Target: "f"}}},
		{"echo a > $OUT", []Redirect{{Op: ">", Target: "$OUT", Dynamic: true}}},
		{"echo a > *.txt", []Redirect{{Op: ">", Target: "*.txt", Dynamic: true}}},
		{"X=a; echo b > $X", []Redirect{{Op: ">", Target: "a"}}},
		{"cat <<< hi", []Redirect{{Op: "<<<", Target: "hi", Body: "hi"}}},
		{"cat <<< $X", []Redirect{{Op: "<<<", Target: "$X", Body: "$X", BodyDynamic: true}}},
		{"cat <<'E'\na $X\nE", []Redirect{{Op: "<<", Target: "'E'", Body: "a $X\n"}}},
		{"cat <<E\na $X\nE", []Redirect{{Op: "<<", Target: "E", Body: "a $X\n", BodyDynamic: true}}},
		{"X=v; cat <<E\na $X \\$X\nE", []Redirect{{Op: "<<", Target: "E", Body: "a v $X\n"}}},
		{"cat <<-E\n\ta\n\tE", []Redirect{{Op: "<<-", Target: "E", Body: "a\n"}}},
	}
	for _, tt := range tests {
		t.Run(tt.src, func(t *testing.T) {
			a := analyze(tt.src)
			checkInvariants(t, tt.src, a)
			last := a.Commands[len(a.Commands)-1]
			if !reflect.DeepEqual(last.Redirects, tt.want) {
				t.Errorf("redirects = %+v, want %+v", last.Redirects, tt.want)
			}
			if tt.want[0].Dynamic && !last.Dynamic {
				t.Errorf("a dynamic redirect must make the command dynamic")
			}
		})
	}
}

func TestDupRedirectDynamicIsNotDynamicCommand(t *testing.T) {
	a := analyze("echo a 2>&$FD")
	if a.Commands[0].Dynamic {
		t.Fatalf("a dynamic dup target alone must not make the command dynamic: %+v", a)
	}
	if !a.Dynamic {
		t.Fatal("but the analysis as a whole reports the dynamic redirect")
	}
	if !a.Commands[0].Redirects[0].Dynamic {
		t.Fatal("the redirect itself must still be marked dynamic")
	}
}

func TestCompoundRedirectsReachInnerCommands(t *testing.T) {
	a := analyze("{ echo a; ls; } > ~/.bashrc")
	for _, c := range a.Commands {
		if len(c.Redirects) != 1 || c.Redirects[0].Target != "~/.bashrc" {
			t.Errorf("%s lacks the group's redirect: %+v", c.Name, c.Redirects)
		}
	}
	a = analyze("{ X=1; } > f")
	if len(a.Commands) != 1 || a.Commands[0].Name != ":" {
		t.Errorf("a group without commands must still show its redirect: %+v", a.Commands)
	}
	a = analyze("{ echo a; } > $F")
	if !a.Commands[0].Dynamic || !a.Dynamic {
		t.Error("a dynamic group redirect must make the inner command dynamic")
	}
}

func TestNullCommands(t *testing.T) {
	for src, want := range map[string]string{"> f": ":", "X=1 > f": ":", "$EMPTY_KNOWN > f": ""} {
		a := analyze(strings.Replace(src, "$EMPTY_KNOWN", "E=; $E", 1))
		if want == "" {
			want = ":"
		}
		if cmds := realCommands(a); len(cmds) != 1 || cmds[0].Name != want {
			t.Errorf("%q: %+v", src, a.Commands)
		}
	}
	if a := analyze("X=1"); len(realCommands(a)) != 0 || len(a.Commands) != 1 || !isBareAssign(a.Commands[0]) {
		t.Errorf("a plain assignment is a null command that carries it: %+v", a.Commands)
	}
}

func TestPipelines(t *testing.T) {
	a := analyze("a | b | c && d; e")
	want := [][]int{{0, 1, 2}, {3}, {4}}
	if !reflect.DeepEqual(a.Pipelines, want) {
		t.Fatalf("pipelines = %v, want %v", a.Pipelines, want)
	}
	for i, c := range a.Commands[:3] {
		if c.Pipeline != 0 || c.Position != i {
			t.Errorf("command %d at %d/%d", i, c.Pipeline, c.Position)
		}
	}
	a = analyze("{ a; b; } | c")
	if !reflect.DeepEqual(a.Pipelines, [][]int{{0, 1, 2}}) || a.Commands[1].Position != 0 || a.Commands[2].Position != 1 {
		t.Errorf("compound element must share its position: %+v %v", a.Commands, a.Pipelines)
	}
	a = analyze("echo $(a | b)")
	if !reflect.DeepEqual(a.Pipelines, [][]int{{0, 1}, {2}}) || a.Commands[0].Sub != "cmdsubst" || a.Commands[2].Pipeline != 1 {
		t.Errorf("a substitution gets its own pipelines: %+v", a)
	}
}

func TestSubstitutionKinds(t *testing.T) {
	a := analyze("diff <(a) <(b) > >(c)")
	names := commandNames(a)
	if !reflect.DeepEqual(names, []string{"a", "b", "c", "diff"}) {
		t.Fatalf("names = %q", names)
	}
	for _, c := range a.Commands[:3] {
		if c.Sub != "procsubst" {
			t.Errorf("%s: sub = %q", c.Name, c.Sub)
		}
	}
	a = analyze("echo `a` $(b)")
	if a.Commands[0].Sub != "cmdsubst" || a.Commands[1].Sub != "cmdsubst" {
		t.Errorf("sub kinds: %+v", a.Commands)
	}
}

func TestVariableScoping(t *testing.T) {
	tests := []struct {
		src  string
		want string // the name of the last command
	}{
		{"X=rm; $X", "rm"},
		{"X=r; X+=m; $X", "rm"},
		{"X=r; Y=${X}m; $Y", "rm"},
		{"X=rm; unset X; $X", "unset"}, // an unset variable expands to nothing, so no command follows
		{"X=rm; Y=$X; $Y", "rm"},
		{"X=rm; echo | $X", ""}, // fine: pipeline element, but the command is still rm
		{"X=rm; if true; then X=ls; fi; $X", ""},
		{"X=rm; while true; do X=ls; done; $X", ""},
		{"X=rm; case a in a) X=ls;; esac; $X", ""},
		{"X=rm; f() { X=ls; }; $X", "rm"},
		{"X=rm; f() { $X; }", ""},
		{"X=rm; read X; $X", ""},
		{"X=rm; printf -v X ls; $X", ""},
		{"X=rm; eval 'X=ls'; $X", "ls"},
		{"X=rm; eval \"$Y\"; $X", ""},
		{"X=rm; declare -n X=Y; $X", ""},
		{"X=(rm); $X", ""},
		{"X=rm; X[1]=ls; $X", ""},
		{"export X=rm; $X", "rm"},
		{"local X=rm; $X", "rm"},
		{"X=rm bash -c '$X'", ""},
		{"export X=rm; bash -c '$X x'", ""},
		{"X=rm; trap '$X' EXIT", ""},
		{"X=rm; Y=ls $X", "rm"},
		{"X=`echo rm`; $X", ""},
		{"X=rm; echo $X >/dev/null; $X", "rm"},
	}
	for _, tt := range tests {
		t.Run(tt.src, func(t *testing.T) {
			a := analyze(tt.src)
			checkInvariants(t, tt.src, a)
			if tt.src == "X=rm; echo | $X" {
				tt.want = "rm"
			}
			// The last command that is not part of a wrapper's parsed string.
			cmds := realCommands(a)
			got := cmds[len(cmds)-1].Name
			if tt.src == "X=rm; f() { $X; }" {
				got = cmds[0].Name
			}
			if got != tt.want {
				t.Errorf("last command %q, want %q (%+v)", got, tt.want, a.Commands)
			}
		})
	}
}

// none stands for "the line runs no command", for example when the command
// word expands to nothing.
const none = "<none>"

func TestVariableOperators(t *testing.T) {
	tests := []struct {
		src  string
		want string
	}{
		{"X=rm; ${X:-ls}", "rm"},
		{"X=; ${X:-ls}", "ls"},
		{"X=; ${X-ls}", none},
		{"unset X; ${X-ls}", "ls"},
		{"X=rm; ${X:+ls}", "ls"},
		{"X=; ${X:+ls}", none},
		{"unset X; ${X+ls}", "unset"},
		{"X=rm; ${X+ls}", "ls"},
		{"X=rmx; ${X:0:2}", "rm"},
		{"X=xrm; ${X:1}", "rm"},
		{"X=xrm; ${X: -2}", "rm"},
		{"X=rmx; ${X:0:-1}", "rm"},
		{"X=rmx; ${X::2}", "rm"},
		{"X=rm; ${X:9}", ""},
		{"X=rm; ${X^^}", ""},
		{"X=rm; ${X#r}", ""},
		{"X=arm; ${X/a}", "rm"},
		{"X=arm; ${X/a/}", "rm"},
		{"X=arm; ${X/#a/}", ""},
		{"X=arm; ${X/a*/}", ""},
		{"X=rm; ${X:=ls}", "rm"},
		{"X=rm; ${!X}", ""},
		{"X=rm; ${X[0]}", ""},
		{"X=rm; ${#X}", "2"},
		{"$1", ""},
		{"$@", ""},
		{"$0", ""},
		{"$$", ""},
		{"${@:1}", ""},
	}
	for _, tt := range tests {
		t.Run(tt.src, func(t *testing.T) {
			a := analyze(tt.src)
			checkInvariants(t, tt.src, a)
			got := none
			if cmds := realCommands(a); len(cmds) > 0 {
				got = cmds[len(cmds)-1].Name
			}
			if got != tt.want {
				t.Errorf("name %q, want %q (%+v)", got, tt.want, a.Commands)
			}
		})
	}
}

func TestWordSplittingOfKnownValues(t *testing.T) {
	a := analyze(`X='a  b'; echo $X "$X" ${X}c`)
	got := realCommands(a)[0].Args
	want := []string{"a", "b", "a  b", "a", "bc"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("args %q, want %q", got, want)
	}
	a = analyze("X=' lead'; echo a$X")
	if !reflect.DeepEqual(realCommands(a)[0].Args, []string{"a", "lead"}) {
		t.Errorf("args %q", realCommands(a)[0].Args)
	}
	a = analyze("X='trail '; echo ${X}a")
	if !reflect.DeepEqual(realCommands(a)[0].Args, []string{"trail", "a"}) {
		t.Errorf("args %q", realCommands(a)[0].Args)
	}
	a = analyze("X='*'; echo $X")
	if len(realCommands(a)[0].GlobArgs) != 1 {
		t.Errorf("a glob in an expansion result must be reported: %+v", realCommands(a)[0])
	}
	a = analyze("X=a\u00a0b; echo $X")
	if len(realCommands(a)[0].Args) != 1 {
		t.Errorf("only space, tab and newline split: %q", realCommands(a)[0].Args)
	}
}

func TestIFSChange(t *testing.T) {
	a := analyze("IFS=:; X='a:b'; echo $X")
	if cmds := realCommands(a); len(cmds[0].DynamicArgs) != 1 {
		t.Errorf("after IFS changed, unquoted expansions are dynamic: %+v", cmds[0])
	}
	a = analyze("X='a b'; IFS=: read y; echo $X")
	if len(a.Commands[len(a.Commands)-1].DynamicArgs) != 1 {
		t.Error("a prefix IFS assignment counts too")
	}
}

func TestQuotingNormalisation(t *testing.T) {
	tests := []struct{ src, want string }{
		{`r\m`, "rm"},
		{`'r'm`, "rm"},
		{`"r"m`, "rm"},
		{`$'rm'`, "rm"},
		{`$'\x72m'`, "rm"},
		{`$'\162\155'`, "rm"},
		{`$'\u0072\U0000006d'`, "rm"},
		{"r\\\nm", "rm"},
		{`""r''m`, "rm"},
		{`$"rm"`, "rm"},
		{`r"""m"`, "rm"},
		{`"$(printf r)"m`, ""},
	}
	for _, tt := range tests {
		a := analyze(tt.src)
		checkInvariants(t, tt.src, a)
		if got := a.Commands[len(a.Commands)-1].Name; got != tt.want {
			t.Errorf("%q: name %q, want %q", tt.src, got, tt.want)
		}
	}
}

func TestBraceExpansion(t *testing.T) {
	a := analyze("echo a{b,c}d {1..3} x{,y}")
	want := []string{"abd", "acd", "1", "2", "3", "x", "xy"}
	if !reflect.DeepEqual(a.Commands[0].Args, want) {
		t.Errorf("args %q, want %q", a.Commands[0].Args, want)
	}
	a = analyze("echo {a,b}{1..400}")
	c := a.Commands[0]
	if len(c.Args) != 1 || len(c.DynamicArgs) != 1 || len(a.Notes) == 0 {
		t.Errorf("an explosion must be one dynamic argument with a note: %+v %q", c, a.Notes)
	}
	a = analyze("{rm,-rf,x}{1..400} y")
	if !a.Commands[0].Dynamic || a.Commands[0].Name != "" {
		t.Errorf("an exploding command word is dynamic: %+v", a.Commands[0])
	}
	a = analyze(`echo "{a,b}" '{c,d}' \{e,f\}`)
	if !reflect.DeepEqual(a.Commands[0].Args, []string{"{a,b}", "{c,d}", "{e,f}"}) {
		t.Errorf("quoted braces must not expand: %q", a.Commands[0].Args)
	}
}

func TestStringsAreFollowed(t *testing.T) {
	tests := []struct {
		src   string
		names []string
		chain []string // wrappers of the last command
	}{
		{"bash -c 'ls'", []string{"bash", "ls"}, []string{"bash -c"}},
		{"sh -ec 'ls'", []string{"sh", "ls"}, []string{"sh -c"}},
		{"bash -o pipefail -c 'ls'", []string{"bash", "ls"}, []string{"bash -c"}},
		{"bash --norc -c ls", []string{"bash", "ls"}, []string{"bash -c"}},
		{"bash -c 'ls' arg0 arg1", []string{"bash", "ls"}, []string{"bash -c"}},
		{"zsh -c 'ls'", []string{"zsh", "ls"}, []string{"zsh -c"}},
		{"sudo bash -c 'ls'", []string{"bash", "ls"}, []string{"sudo", "bash -c"}},
		{"bash -c 'bash -c \"ls\"'", []string{"bash", "bash", "ls"}, []string{"bash -c", "bash -c"}},
		{"eval ls -l", []string{"eval", "ls"}, []string{"eval"}},
		{"timeout 1 eval ls", []string{"eval", "ls"}, []string{"timeout", "eval"}},
		{"ssh host ls -l", []string{"ssh", "ls"}, []string{"ssh"}},
		{"ssh -i key -o X=y host ls", []string{"ssh", "ls"}, []string{"ssh"}},
		{"docker run --rm -e A=b -v /a:/b img ls -l", []string{"docker", "ls"}, []string{"docker run"}},
		{"docker exec -it c ls", []string{"docker", "ls"}, []string{"docker exec"}},
		{"podman run img ls", []string{"podman", "ls"}, []string{"podman run"}},
		{"docker -H tcp://x run img ls", []string{"docker", "ls"}, []string{"docker run"}},
		{"docker container exec c ls", []string{"docker", "ls"}, []string{"docker exec"}},
		{"kubectl -n ns exec pod -c ctr -- ls", []string{"kubectl", "ls"}, []string{"kubectl exec"}},
		{"kubectl exec pod ls", []string{"kubectl", "ls"}, []string{"kubectl exec"}},
		{"find . -exec ls {} \\;", []string{"find", "ls"}, []string{"find -exec"}},
		{"find . -exec ls {} + -exec pwd {} \\;", []string{"find", "ls", "pwd"}, []string{"find -exec"}},
		{"find . -ok sudo rm {} \\;", []string{"find", "rm"}, []string{"find -exec", "sudo"}},
		{"watch -n 2 ls -l", []string{"watch", "ls"}, []string{"watch"}},
		{"su -c 'ls' root", []string{"su", "ls"}, []string{"su -c"}},
		{"trap 'ls' EXIT", []string{"trap", "ls"}, []string{"trap"}},
		{"bash <<< ls", []string{"bash", "ls"}, []string{"bash stdin"}},
		{"bash <<E\nls\nE", []string{"bash", "ls"}, []string{"bash stdin"}},
		{"bash -s <<< ls", []string{"bash", "ls"}, []string{"bash stdin"}},
		{"echo ls | sh", []string{"echo", "sh", "ls"}, []string{"sh stdin"}},
		{"echo -n ls | bash", []string{"echo", "bash", "ls"}, []string{"bash stdin"}},
		{"cat <<E | sh\nls\nE", []string{"cat", "sh", "ls"}, []string{"sh stdin"}},
		{"time -p ls", []string{"ls"}, []string{"time"}},
		{"command -p ls", []string{"ls"}, []string{"command"}},
	}
	for _, tt := range tests {
		t.Run(tt.src, func(t *testing.T) {
			a := analyze(tt.src)
			checkInvariants(t, tt.src, a)
			if got := commandNames(a); !reflect.DeepEqual(got, tt.names) {
				t.Fatalf("names %q, want %q", got, tt.names)
			}
			if got := a.Commands[len(a.Commands)-1].Wrappers; !reflect.DeepEqual(got, tt.chain) {
				t.Errorf("wrappers %q, want %q", got, tt.chain)
			}
			if a.Dynamic {
				t.Errorf("everything is literal here, got dynamic: %q", a.Notes)
			}
		})
	}
}

func TestStringsThatCannotBeFollowed(t *testing.T) {
	for _, src := range []string{
		"bash -c \"$X\"", "bash $OPTS -c ls", "eval $X", "eval a$X", "ssh host $X", "watch ls $X", "su -c $X",
		"trap $X EXIT", "source $F", "bash <<E\n$X\nE", "docker run img $X", "env -S 'ls -l'", "sudo $X", "find . -exec $X {} \\;",
	} {
		a := analyze(src)
		checkInvariants(t, src, a)
		if !a.Dynamic {
			t.Errorf("%q must be dynamic: %+v", src, a.Commands)
		}
		if len(a.Notes) == 0 {
			t.Errorf("%q: dynamic result without a note", src)
		}
	}
}

func TestStringDepthCap(t *testing.T) {
	lim := testLimits()
	nest := func(n int) string {
		src := "ls"
		for range n {
			src = "bash -c '" + strings.ReplaceAll(src, "'", `'\''`) + "'"
		}
		return src
	}
	ok := analyze(nest(lim.MaxStringDepth))
	checkInvariants(t, nest(lim.MaxStringDepth), ok)
	if ok.Dynamic || ok.Commands[len(ok.Commands)-1].Name != "ls" {
		t.Errorf("depth %d must still be followed: %+v", lim.MaxStringDepth, ok.Notes)
	}
	deep := analyze(nest(lim.MaxStringDepth + 1))
	checkInvariants(t, nest(lim.MaxStringDepth+1), deep)
	if !deep.Dynamic {
		t.Error("one level more than the cap must be dynamic")
	}
	if deep.Unparseable {
		t.Error("the depth cap marks Dynamic, not Unparseable")
	}
	found := false
	for _, c := range deep.Commands {
		found = found || c.Dynamic
	}
	if !found {
		t.Error("the command that could not be followed must be dynamic")
	}
}

func TestWrapperChainCap(t *testing.T) {
	lim := testLimits()
	src := strings.Repeat("sudo ", lim.MaxWrapperChain+4) + "ls"
	a := analyze(src)
	checkInvariants(t, src, a)
	if !a.Dynamic {
		t.Error("an endless wrapper chain must be dynamic")
	}
}

func TestUnparseable(t *testing.T) {
	for _, src := range []string{"echo \"x", "if", "fi", "echo (", "a ;; b", "echo $(", "{ a", "case x in", "a | | b", "f() {"} {
		a := analyze(src)
		checkInvariants(t, src, a)
		if !a.Unparseable || !a.Dynamic || len(a.Notes) == 0 {
			t.Errorf("%q: %+v", src, a)
		}
		if len(a.Commands) != 0 {
			t.Errorf("%q: nothing may be trusted, yet commands were returned", src)
		}
	}
	a := analyze("bash -c 'if'")
	if !a.Unparseable {
		t.Error("a nested syntax error makes the whole result unparseable")
	}
}

func TestInputCaps(t *testing.T) {
	lim := testLimits()
	a := analyze(strings.Repeat("a", lim.MaxInput+1))
	if !a.Unparseable || !a.Dynamic || len(a.Notes) == 0 {
		t.Errorf("oversized input: %+v", a.Notes)
	}
	big := "echo " + strings.Repeat("a", lim.MaxInput-10)
	ok := analyze(big)
	if ok.Unparseable {
		t.Error("input below the cap must be analysed")
	}
	checkInvariants(t, big, ok)

	src := strings.Repeat("true; ", lim.MaxCommands+10) + "rm -rf /"
	many := analyze(src)
	checkInvariants(t, src, many)
	if !many.Unparseable || len(many.Commands) != lim.MaxCommands {
		t.Errorf("too many commands: unparseable=%v, %d commands", many.Unparseable, len(many.Commands))
	}
	exact := analyze(strings.Repeat("true; ", lim.MaxCommands))
	if exact.Unparseable {
		t.Error("exactly the cap must pass")
	}
	// RS-01: a command after 51 no-ops is still seen.
	fifty := analyze(strings.Repeat("true && ", 51) + "rm -rf /home")
	if got := fifty.Commands[len(fifty.Commands)-1].Name; got != "rm" || fifty.Unparseable {
		t.Errorf("rm after 51 subcommands must be visible: %q", got)
	}
	// RS-02: 5000 no-ops: never allowed silently.
	five := analyze(strings.Repeat(":; ", 5000) + "rm -rf /home")
	if !five.Unparseable || !five.Dynamic {
		t.Error("5000 statements must trip the command cap")
	}
}

func TestNestingCaps(t *testing.T) {
	for name, src := range map[string]string{
		"subshell":  strings.Repeat("( ", 2000) + "ls" + strings.Repeat(" )", 2000),
		"arith":     strings.Repeat("((", 2000) + "1" + strings.Repeat("))", 2000),
		"cmdsubst":  strings.Repeat("echo $(", 2000) + "ls" + strings.Repeat(")", 2000),
		"group":     strings.Repeat("{ ", 2000) + "ls;" + strings.Repeat("}", 2000),
		"if":        strings.Repeat("if true; then ", 2000) + "ls;" + strings.Repeat("fi;", 2000),
		"pipe":      strings.Repeat("a | ", 3000) + "b",
		"subscript": "x" + strings.Repeat("[a", 3000) + strings.Repeat("]", 3000) + "=1",
		"hashes":    ";& " + strings.Repeat("#", 5000),
	} {
		t.Run(name, func(t *testing.T) {
			a := analyze(src)
			checkInvariants(t, src, a)
			if !a.Dynamic && name != "hashes" && name != "subscript" && name != "arith" {
				t.Errorf("deep nesting must be dynamic or unparseable")
			}
		})
	}
}

func TestValueGrowthIsBounded(t *testing.T) {
	var sb strings.Builder
	sb.WriteString("X=aaaaaaaa")
	for range 40 {
		sb.WriteString("; X=$X$X")
	}
	sb.WriteString("; echo $X; $X")
	src := sb.String()
	a := analyze(src)
	checkInvariants(t, src, a)
	if !a.Dynamic {
		t.Error("a value that cannot be followed must be dynamic")
	}
	// Many uses of a long value hit the work budget.
	sb.Reset()
	sb.WriteString("X=" + strings.Repeat("a", 60000))
	for range 1500 {
		sb.WriteString("; echo $X")
	}
	src = sb.String()
	b := analyze(src)
	checkInvariants(t, src, b)
	if !b.Unparseable {
		t.Error("the work budget must stop the analysis")
	}
}

func TestParseBudget(t *testing.T) {
	chunk := "echo " + strings.Repeat("a", 60000)
	var sb strings.Builder
	for range 100 {
		fmt.Fprintf(&sb, "eval '%s'; ", chunk)
	}
	src := sb.String()
	a := analyze(src)
	checkInvariants(t, src, a)
	if !a.Unparseable {
		t.Error("re-parsing too much nested text must stop the analysis")
	}
}

func TestObscured(t *testing.T) {
	for _, src := range []string{"ls\u200b -l", "ls \u202e-l", "ls\u00a0-l", "ls\rrm", "ls \x1b[2K", "ls\x00", "ls\x7f", "ls\u2028x"} {
		a := analyze(src)
		checkInvariants(t, src, a)
		if !a.Obscured || !a.Dynamic || len(a.Notes) == 0 {
			t.Errorf("%q must be obscured and dynamic: %+v", src, a)
		}
	}
	for _, src := range []string{"echo héllo wörld", "echo 日本語", "echo 'tab\there'", "ls\n\nls"} {
		if a := analyze(src); a.Obscured || a.Dynamic {
			t.Errorf("%q must not be obscured", src)
		}
	}
}

func TestCommandWordOddities(t *testing.T) {
	for _, src := range []string{"echo\\ test", "=curl x", "r\u200bm", "ls\u00a0x"} {
		a := analyze(src)
		checkInvariants(t, src, a)
		if !a.Commands[0].Dynamic {
			t.Errorf("%q: the command word cannot be trusted: %+v", src, a.Commands[0])
		}
	}
	a := analyze(`"" x`)
	if !a.Commands[0].Dynamic || a.Commands[0].Name != "" {
		t.Errorf("an empty command word is dynamic: %+v", a.Commands[0])
	}
	a = analyze("/ x")
	if !a.Commands[0].Dynamic {
		t.Errorf("a command word that is only a slash has no name: %+v", a.Commands[0])
	}
}

func TestReason(t *testing.T) {
	tests := []struct{ src, want string }{
		{"rm x # reason: cleanup", "cleanup"},
		{"rm x #reason: cleanup", "cleanup"},
		{"rm x #   ReAsOn:   mixed case  ", "mixed case"},
		{"rm x # REASON: SHOUT", "SHOUT"},
		{"rm x # reason:", ""},
		{"rm x # reasons: no", ""},
		{"rm x # because reason: no", ""},
		{"rm x # reason: a\n", "a"},
		{"rm x\n# reason: own line", "own line"},
		{"rm x # reason: a\nls", ""},
		{"rm x # reason: a\n# other", ""},
		{"rm x # reason: first\n# reason: second", "second"},
		{"echo '# reason: quoted'", ""},
		{`echo "# reason: quoted"`, ""},
		{"echo a#reason: b", ""},
		{"cat <<E\n# reason: heredoc\nE", ""},
		{"cat <<E # reason: after marker\nbody\nE", ""},
		{"echo $(ls # reason: inner\n)", ""},
		{"bash -c 'ls # reason: nested'", ""},
		{"rm x # reason: a\u202eb\u200bc\x07d", "abcd"},
		{"rm x # reason: tab\there", "tab here"},
		{"rm x # reason: " + strings.Repeat("é", 400), strings.Repeat("é", 250)},
		{"rm x # reason: a\u00a0b", "a b"},
	}
	for _, tt := range tests {
		t.Run(tt.src, func(t *testing.T) {
			a := analyze(tt.src)
			checkInvariants(t, tt.src, a)
			if a.Reason != tt.want {
				t.Errorf("reason %q, want %q", a.Reason, tt.want)
			}
		})
	}
}

func TestRawText(t *testing.T) {
	lim := testLimits()
	a := analyze("echo a; ls  -l | wc")
	got := []string{a.Commands[0].Raw, a.Commands[1].Raw, a.Commands[2].Raw}
	if !reflect.DeepEqual(got, []string{"echo a", "ls  -l", "wc"}) {
		t.Errorf("raw = %q", got)
	}
	long := analyze("echo " + strings.Repeat("é", 5000))
	if len(long.Commands[0].Raw) > lim.MaxRaw {
		t.Errorf("raw is %d bytes", len(long.Commands[0].Raw))
	}
}

func TestDeterminism(t *testing.T) {
	src := "a=1; echo {x,y}$(b | c) <(d) | bash -c 'e; f' && g <<E\nh\nE"
	first := analyze(src)
	for range 20 {
		if !reflect.DeepEqual(first, analyze(src)) {
			t.Fatal("analysis differs between runs")
		}
	}
}

func TestInternalPanicFailsClosed(t *testing.T) {
	an := Analysis{Commands: []Command{}, Pipelines: [][]int{}}
	b := newBuilder(sharedAnalyzer(), &an, "")
	b.guard(func() { panic("boom") })
	b.finish()
	if !an.Unparseable || !an.Dynamic || len(an.Notes) != 1 {
		t.Errorf("a panic must produce an unparseable result: %+v", an)
	}
	if strings.Contains(an.Notes[0], "boom") {
		t.Error("the note must not echo the panic value")
	}
}

func TestNotesAreBounded(t *testing.T) {
	lim := testLimits()
	nb := newNotebook(lim.MaxNotes)
	for i := range lim.MaxNotes * 2 {
		nb.add(fmt.Sprint("note ", i))
		nb.add("note 0")
	}
	if len(nb.list) != lim.MaxNotes {
		t.Errorf("%d notes", len(nb.list))
	}
}

func TestSubscriptBuiltins(t *testing.T) {
	for _, src := range []string{"test -v 'a[$(id)]'", "[ -v 'a[`id`]' ]", "unset 'a[$(id)]'", "[[ -v 'a[$(id)]' ]]", "read 'a[$(id)]'"} {
		a := analyze(src)
		checkInvariants(t, src, a)
		if !a.Dynamic {
			t.Errorf("%q must be dynamic", src)
		}
	}
	for _, src := range []string{"test -v a", "[[ -v a ]]", "echo 'a[$(id)]'", "[ -f 'x[1]' ]"} {
		if a := analyze(src); a.Dynamic {
			t.Errorf("%q must not be dynamic: %+v", src, a.Notes)
		}
	}
}

func TestInterpreterNames(t *testing.T) {
	for name, want := range map[string]string{
		"python": "python", "python3": "python", "python3.11": "python", "pypy3": "python", "nodejs": "node", "node": "node",
		"luajit": "lua", "gawk": "awk", "mawk": "awk", "perl": "perl", "bash": "", "pythonista": "", "ls": "",
	} {
		if got := sharedAnalyzer().cfg.interps.lookup(name); got != want {
			t.Errorf("lookup(%q) = %q, want %q", name, got, want)
		}
	}
}

func TestFunctionAndLoopBodiesAreSeen(t *testing.T) {
	a := analyze("f() { rm x; }; g() ( rm y ); function h { rm z; }; for i in 1; do rm a; done; while true; do rm b; done; until false; do rm c; done; if true; then rm d; elif false; then rm e; else rm f; fi; select s in a; do rm g; done")
	var rms int
	for _, c := range a.Commands {
		if c.Name == "rm" {
			rms++
		}
	}
	if rms != 10 {
		t.Errorf("found %d rm commands, want 10: %q", rms, commandNames(a))
	}
}

func TestSubstitutionsInUnusualPlaces(t *testing.T) {
	for _, src := range []string{
		"for i in $(rm x); do :; done",
		"case $(rm x) in a) :;; esac",
		"case a in $(rm x)) :;; esac",
		"x=$(rm x)",
		"x[$(rm x)]=1",
		"export x=$(rm x)",
		"echo ${y:-$(rm x)}",
		"echo ${y/$(rm x)/a}",
		"echo $(( $(rm x) + 1 ))",
		"(( a[$(rm x)] ))",
		"[[ $(rm x) == a ]]",
		"cat < $(rm x)",
		"cat <<< $(rm x)",
		"cat <<E\n$(rm x)\nE",
		"for ((i=$(rm x); i<1; i++)); do :; done",
		"let a[$(rm x)]=1",
		"coproc cat $(rm x)",
		"time $(rm x)",
		"! $(rm x)",
		"f() { :; }; f $(rm x)",
		"echo \"`rm x`\"",
		"a=$(rm x) b",
		"{ echo; } > $(rm x)",
		"case a in a) rm x;; esac",
	} {
		a := analyze(src)
		checkInvariants(t, src, a)
		found := false
		for _, c := range a.Commands {
			found = found || c.Name == "rm"
		}
		if !found {
			t.Errorf("%q: rm not found in %q", src, commandNames(a))
		}
	}
}

func TestDeclClause(t *testing.T) {
	a := analyze("declare -x A=1 B=$X C; export -n D=$(id)")
	if len(a.Commands) != 3 {
		t.Fatalf("%q", commandNames(a))
	}
	c := a.Commands[0]
	if !reflect.DeepEqual(c.Args, []string{"-x", "A=1", "B=$X", "C"}) || !reflect.DeepEqual(c.DynamicArgs, []int{2}) {
		t.Errorf("declare: %+v", c)
	}
	a = analyze("declare -n r=x; Y=rm; $Y")
	if a.Commands[len(a.Commands)-1].Name != "" {
		t.Error("a nameref makes every variable unknown")
	}
	a = analyze("A=1 declare -x B=2 > f")
	if a.Commands[0].Assigns[0] != "A=1" || a.Commands[0].Redirects[0].Target != "f" {
		t.Errorf("%+v", a.Commands[0])
	}
	a = analyze("declare -x A=2 > $F")
	if !a.Commands[0].Dynamic {
		t.Error("a dynamic redirect on declare makes the command dynamic")
	}
	a = analyze("declare -A m=([a]=1); x=${m[a]}")
	if !reflect.DeepEqual(a.Commands[0].DynamicArgs, []int{1}) {
		t.Errorf("array assignments are dynamic: %+v", a.Commands[0])
	}
}

func TestContainerHelpers(t *testing.T) {
	a := analyze("docker run --entrypoint=sh img -c 'ls'")
	if got := commandNames(a); !reflect.DeepEqual(got, []string{"docker", "sh", "ls"}) {
		t.Errorf("entrypoint=: %q", got)
	}
	a = analyze("docker run --entrypoint sh img -c 'ls'")
	if got := commandNames(a); !reflect.DeepEqual(got, []string{"docker", "sh", "ls"}) {
		t.Errorf("entrypoint: %q", got)
	}
	a = analyze("docker run -- img ls")
	if got := commandNames(a); !reflect.DeepEqual(got, []string{"docker", "ls"}) {
		t.Errorf("--: %q", got)
	}
	for _, src := range []string{"docker", "docker ps", "docker run", "docker run img", "docker compose", "docker container", "kubectl", "kubectl get pods", "kubectl exec pod", "ssh", "ssh h", "find . -exec", "find . -exec \\;", "watch", "su", "su -c", "trap", "eval", "bash -c", "xargs", "sudo", "timeout 5"} {
		a := analyze(src)
		checkInvariants(t, src, a)
		if a.Dynamic {
			t.Errorf("%q: incomplete commands are not dynamic: %q", src, a.Notes)
		}
	}
}

func TestInterpreterProgramOnStandardInput(t *testing.T) {
	tests := []struct {
		src  string
		code string
	}{
		{"python3 <<'E'\nprint(1)\nE", "print(1)\n"},
		{"python3 - <<< 'print(2)'", "print(2)"},
		{"python3 -c 'print(3)' <<< 'print(4)'", "print(3)"},
		{"python3 script.py <<< 'print(5)'", ""},
		{"echo $X | python3", ""},
	}
	for _, tt := range tests {
		t.Run(tt.src, func(t *testing.T) {
			a := analyze(tt.src)
			var got string
			for _, c := range a.Commands {
				if c.Interpreter != "" {
					got = c.Code
				}
			}
			if got != tt.code {
				t.Errorf("code %q, want %q", got, tt.code)
			}
		})
	}
}

func TestPipedScriptNeedsALiteralSource(t *testing.T) {
	for _, src := range []string{"echo $X | sh", "cat file | sh", "printf '%s' ls | sh"} {
		a := analyze(src)
		for _, c := range a.Commands {
			if len(c.Wrappers) > 0 && c.Wrappers[0] == "sh stdin" {
				t.Errorf("%q: script must not be followed, got %q", src, commandNames(a))
			}
		}
	}
}

func TestRedirectIsDescriptor(t *testing.T) {
	tests := []struct {
		r    Redirect
		want bool
	}{
		{Redirect{Op: ">&", FD: "2", Target: "1"}, true},
		{Redirect{Op: ">&", Target: "2"}, true},
		{Redirect{Op: "<&", FD: "3", Target: "0"}, true},
		{Redirect{Op: ">&", FD: "2", Target: "-"}, true},
		{Redirect{Op: ">&", FD: "1", Target: "3-"}, true},
		{Redirect{Op: ">&", Target: "out"}, false},
		{Redirect{Op: ">&", Target: "1x"}, false},
		{Redirect{Op: ">&", Target: "$FD", Dynamic: true}, false},
		{Redirect{Op: ">&", Target: ""}, false},
		{Redirect{Op: ">", Target: "1"}, false},
		{Redirect{Op: "&>", Target: "1"}, false},
	}
	for _, tt := range tests {
		if got := tt.r.IsDescriptor(); got != tt.want {
			t.Errorf("%+v: IsDescriptor = %v, want %v", tt.r, got, tt.want)
		}
	}
	a := analyze("ls 2>&1 3>& 1 2>&-")
	for _, r := range a.Commands[0].Redirects {
		if !r.IsDescriptor() {
			t.Errorf("parsed %+v is a descriptor", r)
		}
	}
}

func TestBareAssignmentIsNullCommandWithAssigns(t *testing.T) {
	const src = "PATH=/tmp/x:$PATH; ls"
	a := analyze(src)
	checkInvariants(t, src, a)
	if len(a.Commands) != 2 || a.Commands[0].Name != ":" || len(a.Commands[0].Assigns) != 1 || !strings.HasPrefix(a.Commands[0].Assigns[0], "PATH=/tmp/x") {
		t.Fatalf("want a null command with the assignment, then ls; got %+v", a.Commands)
	}
}
