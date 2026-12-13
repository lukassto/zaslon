package shell

import (
	"reflect"
	"strings"
	"testing"
)

// overlayTable declares the three shapes a user wrapper can have. The program
// names are made up: the public tables carry no private tool.
const overlayTable = `wrappers:
  vault-run:
    subcommand: run
    separator: true
    with_arg: [--env, --as]
    assign_flags: [--env]
  lane:
    subcommand: exec
    with_arg: [--env, --as]
    assign_flags: [--env]
  pipe:
    positional: 0
  twopos:
    separator: true
    positional: 1
`

func overlayAnalyzer(t testing.TB, table string) *Analyzer {
	t.Helper()
	a, err := New(Options{Wrappers: []byte(table)})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return a
}

func TestOverlayUnwrapsWithSubcommandAndSeparator(t *testing.T) {
	a := overlayAnalyzer(t, overlayTable)
	tests := []struct {
		name, src string
		wantName  string
		wantArgs  []string
		wrappers  []string
	}{
		{"force push behind the wrapper", "vault-run run --env X=a/b#c -- git push --force origin main", "git", []string{"push", "--force", "origin", "main"}, []string{"vault-run"}},
		{"env value with slash and hash", "vault-run run --env A=b/c#d -- git push --force origin main", "git", []string{"push", "--force", "origin", "main"}, []string{"vault-run"}},
		{"role flag", "vault-run --as admin run -- kubectl delete ns x", "kubectl", []string{"delete", "ns", "x"}, []string{"vault-run"}},
		{"unknown flag with a value before the separator", "vault-run run --newflag v1 -- git push -f", "git", []string{"push", "-f"}, []string{"vault-run"}},
		{"nested wrappers", "sudo vault-run run -- env A=1 vault-run run -- git push -f", "git", []string{"push", "-f"}, []string{"sudo", "vault-run", "env", "vault-run"}},
		{"sub-command and no separator", "lane --as admin exec git push --force origin main", "git", []string{"push", "--force", "origin", "main"}, []string{"lane"}},
		{"no separator needed", "pipe git push -f", "git", []string{"push", "-f"}, []string{"pipe"}},
		{"positional after the separator", "twopos -- 5 rm -rf x", "rm", []string{"-rf", "x"}, []string{"twopos"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			an := a.Analyze(tt.src)
			checkInvariantsWith(t, a, tt.src, an)
			last := an.Commands[len(an.Commands)-1]
			if last.Name != tt.wantName || !reflect.DeepEqual(last.Args, tt.wantArgs) || !reflect.DeepEqual(last.Wrappers, tt.wrappers) {
				t.Errorf("got %q %q wrappers %q, want %q %q wrappers %q", last.Name, last.Args, last.Wrappers, tt.wantName, tt.wantArgs, tt.wrappers)
			}
		})
	}
}

func TestOverlayRecordsAssignFlags(t *testing.T) {
	a := overlayAnalyzer(t, overlayTable)
	tests := []struct {
		src  string
		want []string
	}{
		{"vault-run run --env TOKEN=roles/a#b -- git status", []string{"TOKEN=roles/a#b"}},
		{"vault-run run --env=TOKEN=x --as admin -- git status", []string{"TOKEN=x"}},
		{"vault-run run --env A=1 --env B=2 -- ls", []string{"A=1", "B=2"}},
		{"lane --env A=1 exec ls", []string{"A=1"}},
		{"lane exec --env A=1 ls", []string{"A=1"}},
		{"vault-run run --env notanassignment -- ls", nil},
		{"vault-run run --as admin -- ls", nil},
	}
	for _, tt := range tests {
		an := a.Analyze(tt.src)
		checkInvariantsWith(t, a, tt.src, an)
		got := an.Commands[len(an.Commands)-1].Assigns
		if !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%q: assigns %q, want %q", tt.src, got, tt.want)
		}
	}
}

func TestOverlayLeavesOtherUsesAlone(t *testing.T) {
	a := overlayAnalyzer(t, overlayTable)
	for _, src := range []string{
		"vault-run get -- git push -f",       // other sub-command
		"vault-run --env X=1 -- git push -f", // sub-command missing
		"vault-run run git push -f",          // separator missing
		"vault-run run --",                   // nothing follows
		"vault-run run -- ",                  // nothing follows
		"lane --as admin get git push -f",    // other sub-command
		"vault-run",                          // bare program
		"lane exec",                          // nothing follows
		"vault-run run --as admin --env X=1", // no separator at all
	} {
		an := a.Analyze(src)
		checkInvariantsWith(t, a, src, an)
		if got := an.Commands[0]; got.Name != strings.Fields(src)[0] || len(got.Wrappers) != 0 {
			t.Errorf("%q: got %q wrappers %q, want the program itself", src, got.Name, got.Wrappers)
		}
	}
}

func TestOverlayDynamicCommandStaysDynamic(t *testing.T) {
	a := overlayAnalyzer(t, overlayTable)
	an := a.Analyze(`vault-run run -- $CMD push`)
	if len(an.Commands) != 1 || !an.Commands[0].Dynamic {
		t.Errorf("a command word computed behind the wrapper must be dynamic: %+v", an.Commands)
	}
}

func TestOverlayCannotRedefineBuiltIn(t *testing.T) {
	_, err := New(Options{Wrappers: []byte("wrappers:\n  sudo:\n    separator: true\n")})
	if err == nil || !strings.Contains(err.Error(), "built-in") {
		t.Errorf("err = %v, want the built-in name refused", err)
	}
}

func TestMalformedOverlayIsRejected(t *testing.T) {
	cases := []struct{ name, table, want string }{
		{"not yaml", "wrappers: [", "wrappers overlay"},
		{"unknown key", "wrappers:\n  x:\n    bogus: 1\n", "bogus"},
		{"bad program name", "wrappers:\n  \"a b\": {}\n", "malformed wrapper name"},
		{"bad subcommand", "wrappers:\n  x:\n    subcommand: \"a b\"\n", "malformed subcommand"},
		{"bad flag", "wrappers:\n  x:\n    with_arg: [env]\n", "malformed entry"},
		{"negative positional", "wrappers:\n  x:\n    positional: -2\n", "negative"},
		{"separator with no_command", "wrappers:\n  x:\n    separator: true\n    no_command: [-v]\n", "separator cannot be combined"},
		{"wrong type", "wrappers:\n  x: 3\n", "wrappers overlay"},
		{"too large", "# " + strings.Repeat("x", MaxInput) + "\n", "larger than"},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			_, err := New(Options{Wrappers: []byte(tt.table)})
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("err = %v, want it to contain %q", err, tt.want)
			}
		})
	}
}

func TestEmptyOverlayChangesNothing(t *testing.T) {
	for _, table := range []string{"", "# only a comment\n", "wrappers: {}\n"} {
		if _, err := New(Options{Wrappers: []byte(table)}); err != nil {
			t.Errorf("overlay %q: %v", table, err)
		}
	}
}

// FuzzOverlay feeds arbitrary text as a wrapper table. Loading must not panic
// and an accepted table must still analyse a command without breaking the
// invariants.
func FuzzOverlay(f *testing.F) {
	f.Add(overlayTable)
	f.Add("")
	f.Add("wrappers:\n  x:\n    with_arg: [-a]\n    positional: 1\n")
	f.Add("wrappers: {x: {subcommand: run}}")
	f.Fuzz(func(t *testing.T, table string) {
		if len(table) > 1<<14 {
			t.Skip("keep the fuzz iterations fast")
		}
		a, err := New(Options{Wrappers: []byte(table)})
		if err != nil {
			return
		}
		const src = "x run -a v -- git push -f; sudo x -- ls"
		checkInvariantsWith(t, a, src, a.Analyze(src))
	})
}

func normalOpts(c Command) []string {
	var out []string
	for _, o := range c.WrapperOpts {
		out = append(out, o.Wrapper+":"+o.Normal())
	}
	return out
}

func TestWrapperOptionsAreRecordedPerLayer(t *testing.T) {
	a := overlayAnalyzer(t, overlayTable)
	tests := []struct {
		name, src string
		want      []string
	}{
		{"separator wrapper, flag before the sub-command", "vault-run --as admin run -- ls", []string{"vault-run:--as=admin"}},
		{"separator wrapper, equals spelling", "vault-run run --as=admin -- ls", []string{"vault-run:--as=admin"}},
		{"separator wrapper, both spellings read the same", "vault-run run --as admin -- ls", []string{"vault-run:--as=admin"}},
		{"assign flag is also an option", "vault-run run --env A=1 --as ro -- ls", []string{"vault-run:--env=A=1", "vault-run:--as=ro"}},
		{"unknown flag is a flag without a value", "vault-run run --verbose -- ls", []string{"vault-run:--verbose"}},
		{"no options", "vault-run run -- ls", nil},
		{"words after the separator are not options", "vault-run run -- ls --as admin", nil},
		{"wrapper without separator", "lane --as admin exec ls", []string{"lane:--as=admin"}},
		{"wrapper without separator, after the sub-command", "lane exec --as admin ls", []string{"lane:--as=admin"}},
		{"built-in sudo", "sudo -u root ls", []string{"sudo:-u=root"}},
		{"built-in sudo, joined short form", "sudo -uroot ls", []string{"sudo:-u=root"}},
		{"built-in sudo, long form", "sudo --user=root ls", []string{"sudo:--user=root"}},
		{"built-in env", "env -i FOO=1 ls", []string{"env:-i"}},
		{"built-in env, unset takes a value", "env -u HOME ls", []string{"env:-u=HOME"}},
		{
			"nested layers, outermost first", "sudo -u root vault-run --as admin run -- env -i ls",
			[]string{"sudo:-u=root", "vault-run:--as=admin", "env:-i"},
		},
		{"inherited through bash -c", "sudo -u root bash -c 'vault-run --as admin run -- ls'", []string{"sudo:-u=root", "vault-run:--as=admin"}},
		{"timeout positional is not an option", "timeout -s KILL 5 ls", []string{"timeout:-s=KILL"}},
		{"benign twin: command with the same flags", "ls --as admin", nil},
		{"benign twin: wrapper not followed", "vault-run get --as admin -- ls", nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			an := a.Analyze(tt.src)
			checkInvariantsWith(t, a, tt.src, an)
			got := normalOpts(an.Commands[len(an.Commands)-1])
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("%q: options %q, want %q", tt.src, got, tt.want)
			}
		})
	}
}

func TestWrapperOptionEdgeForms(t *testing.T) {
	a := overlayAnalyzer(t, overlayTable)
	tests := []struct {
		name, src string
		want      []string
	}{
		{"separator with a value", "vault-run run --=0 -- 00", []string{"vault-run:--=0"}},
		{"separator with an empty value", "vault-run run --= -- ls", []string{"vault-run:--="}},
		{"bare separator is no option", "vault-run run -- ls", nil},
		{"three dashes with a value", "vault-run run ---x=1 -- ls", []string{"vault-run:---x=1"}},
		{"three dashes without a value", "vault-run run ---x -- ls", []string{"vault-run:---x"}},
		{"lone dash with a value", "vault-run run -=1 -- ls", []string{"vault-run:-=1"}},
		{"empty value keeps the flag", "vault-run run --as= -- ls", []string{"vault-run:--as="}},
		{"value with a further equals sign", "vault-run run --as=a=b -- ls", []string{"vault-run:--as=a=b"}},
		{"before the sub-command", "vault-run --=0 run -- ls", []string{"vault-run:--=0"}},
		{"built-in wrapper", "sudo --=0 ls", []string{"sudo:--=0"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			an := a.Analyze(tt.src)
			checkInvariantsWith(t, a, tt.src, an)
			for _, c := range an.Commands {
				for _, o := range c.WrapperOpts {
					if o.Flag == "--" || !strings.HasPrefix(o.Flag, "-") {
						t.Errorf("%q: malformed option %+v", tt.src, o)
					}
				}
			}
			if got := normalOpts(an.Commands[len(an.Commands)-1]); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("%q: options %q, want %q", tt.src, got, tt.want)
			}
		})
	}
}

func FuzzWrapperOptions(f *testing.F) {
	for _, s := range []string{
		"vault-run --as admin run -- ls", "vault-run run --as=admin --env A=1 -- ls", "sudo -u root -uroot env -i -u X ls",
		"lane exec --as", "vault-run run --", "sudo -- ls", "vault-run run -- vault-run run --as x -- ls", "sudo -u",
	} {
		f.Add(s)
	}
	az := overlayAnalyzer(f, overlayTable)
	f.Fuzz(func(t *testing.T, src string) {
		if len(src) > 1<<14 {
			t.Skip("keep the fuzz iterations fast")
		}
		an := az.Analyze(src)
		checkInvariantsWith(t, az, src, an)
		for _, c := range an.Commands {
			layers := map[string]bool{}
			for _, w := range c.Wrappers {
				layers[w] = true
			}
			for _, o := range c.WrapperOpts {
				if o.Flag == "" || o.Flag == "--" || (!o.HasValue && o.Value != "") || !strings.HasPrefix(o.Flag, "-") {
					t.Fatalf("%q: malformed option %+v", src, o)
				}
				if !layers[o.Wrapper] {
					t.Fatalf("%q: option %+v of a wrapper that is not in the chain %q", src, o, c.Wrappers)
				}
			}
		}
		if again := az.Analyze(src); !reflect.DeepEqual(an, again) {
			t.Fatalf("%q: analysis is not deterministic", src)
		}
	})
}
