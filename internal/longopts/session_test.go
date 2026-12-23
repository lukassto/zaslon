package longopts

import (
	"reflect"
	"testing"
	"testing/fstest"
)

const testIndex = `
version: 1
tools:
  - {names: [git], abbreviates: true, table: git.yml, evidence: test}
  - {names: [rm], abbreviates: true, table: rm.yml, evidence: test}
  - {names: [curl], abbreviates: false, evidence: test}
`

const testGit = `
version: 1
global_value_options: [-C, -c, --git-dir]
common: [--help]
commands:
  push: [--force, --force-with-lease, --force-if-includes, --delete, --dry-run, --no-verify, --verify, --receive-pack, --mirror]
  clean: [--force, --dry-run]
`

const testRm = `
version: 1
common: [--recursive, --force, --no-preserve-root, --preserve-root, --dir]
`

func testResolver() *Resolver {
	return New(fstest.MapFS{
		"data/tools.yml": {Data: []byte(testIndex)},
		"data/git.yml":   {Data: []byte(testGit)},
		"data/rm.yml":    {Data: []byte(testRm)},
	})
}

func TestExpand(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name    string
		tool    string
		args    []string
		at      int
		want    []string
		certain bool
	}{
		{"unique prefix", "git", []string{"push", "--mirr"}, 1, []string{"--mirror"}, true},
		{"unique prefix of a value option", "git", []string{"push", "--receive"}, 1, []string{"--receive-pack"}, true},
		{
			"ambiguous prefix gives every candidate", "git",
			[]string{"push", "--forc"},
			1,
			[]string{"--force", "--force-if-includes", "--force-with-lease"},
			false,
		},
		{"exact name wins over longer names", "git", []string{"push", "--force"}, 1, []string{"--force"}, true},
		{"exact name of the shorter option", "git", []string{"push", "--force-with-lease"}, 1, []string{"--force-with-lease"}, true},
		{"negation abbreviation", "git", []string{"push", "--no-verif"}, 1, []string{"--no-verify"}, true},
		{"positive and negative spelling differ", "git", []string{"push", "--verif"}, 1, []string{"--verify"}, true},
		{"unknown prefix stays", "git", []string{"push", "--bogus"}, 1, []string{"--bogus"}, true},
		{"options of another command are not used", "git", []string{"clean", "--mirr"}, 1, []string{"--mirr"}, true},
		{"common options apply", "git", []string{"push", "--hel"}, 1, []string{"--help"}, true},
		{"before the command word nothing is expanded", "git", []string{"--forc", "push"}, 0, []string{"--forc"}, true},
		{"the command word itself", "git", []string{"push"}, 0, []string{"push"}, true},
		{"global option value is skipped", "git", []string{"-C", "dir", "push", "--mirr"}, 3, []string{"--mirror"}, true},
		{"global option with attached value", "git", []string{"--git-dir=x", "push", "--mirr"}, 2, []string{"--mirror"}, true},
		{"end of options is not expanded", "git", []string{"push", "--"}, 1, []string{"--"}, true},
		{"short option stays", "git", []string{"push", "-f"}, 1, []string{"-f"}, true},
		{"a lone dash stays", "git", []string{"push", "-"}, 1, []string{"-"}, true},
		{"unknown command is not expanded", "git", []string{"frobnicate", "--mirr"}, 1, []string{"--mirr"}, true},
		{"no command word", "git", []string{"--version"}, 0, []string{"--version"}, true},
		{"command word after the end of options is no command", "git", []string{"--", "push", "--mirr"}, 2, []string{"--mirr"}, true},
		{"tool without commands expands anywhere", "rm", []string{"--recurs", "x"}, 0, []string{"--recursive"}, true},
		{"flat tool unique prefix of two names", "rm", []string{"--pr"}, 0, []string{"--preserve-root"}, true},
		{"flat tool negated name", "rm", []string{"--no"}, 0, []string{"--no-preserve-root"}, true},
		{"flat tool unique prefix", "rm", []string{"--re"}, 0, []string{"--recursive"}, true},
		{"flat tool short prefix", "rm", []string{"--d"}, 0, []string{"--dir"}, true},
		{"tool name in upper case", "RM", []string{"--recurs"}, 0, []string{"--recursive"}, true},
		{"tool that refuses abbreviations", "curl", []string{"--insec"}, 0, []string{"--insec"}, true},
		{"unknown tool", "frob", []string{"--insec"}, 0, []string{"--insec"}, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			s := testResolver().Session(tc.tool, tc.args)
			got, certain := s.Expand(tc.at, tc.args[tc.at])
			if !reflect.DeepEqual(got, tc.want) || certain != tc.certain {
				t.Fatalf("Expand(%v, %q) = %v, %v; want %v, %v", tc.args, tc.args[tc.at], got, certain, tc.want, tc.certain)
			}
		})
	}
}

func TestNilSessionExpandsNothing(t *testing.T) {
	t.Parallel()
	var s *Session
	got, certain := s.Expand(3, "--forc")
	if !reflect.DeepEqual(got, []string{"--forc"}) || !certain {
		t.Fatalf("got %v, %v", got, certain)
	}
	var r *Resolver
	if r.Session("git", []string{"push"}) != nil {
		t.Fatal("a nil resolver must give no session")
	}
}

func TestBrokenDataGivesNoSession(t *testing.T) {
	t.Parallel()
	r := New(fstest.MapFS{"data/tools.yml": {Data: []byte("not: [valid")}})
	if r.Session("git", []string{"push"}) != nil {
		t.Fatal("broken data must give no session")
	}
	if err := r.Validate(); err == nil {
		t.Fatal("Validate must report broken data")
	}
}

func TestLoadRejectsBadData(t *testing.T) {
	t.Parallel()
	good := map[string]string{"data/tools.yml": testIndex, "data/git.yml": testGit, "data/rm.yml": testRm}
	cases := []struct{ name, file, data string }{
		{"missing evidence", "data/tools.yml", "version: 1\ntools:\n  - {names: [rm], abbreviates: true, table: rm.yml}\n"},
		{"abbreviates unset", "data/tools.yml", "version: 1\ntools:\n  - {names: [rm], table: rm.yml, evidence: x}\n"},
		{"table missing for a tool that abbreviates", "data/tools.yml", "version: 1\ntools:\n  - {names: [rm], abbreviates: true, evidence: x}\n"},
		{"table on a tool that does not", "data/tools.yml", "version: 1\ntools:\n  - {names: [rm], abbreviates: false, table: rm.yml, evidence: x}\n"},
		{"duplicate name", "data/tools.yml", "version: 1\ntools:\n  - {names: [rm], abbreviates: false, evidence: x}\n  - {names: [rm], abbreviates: false, evidence: x}\n"},
		{"unknown key", "data/tools.yml", "version: 1\ntools:\n  - {names: [rm], abbreviates: false, evidence: x, extra: 1}\n"},
		{"empty names", "data/tools.yml", "version: 1\ntools:\n  - {names: [], abbreviates: false, evidence: x}\n"},
		{"bad option spelling", "data/rm.yml", "version: 1\ncommon: [-r]\n"},
		{"option with a space", "data/rm.yml", "version: 1\ncommon: ['--a b']\n"},
		{"empty table", "data/rm.yml", "version: 1\n"},
		{"bad global option", "data/git.yml", "version: 1\nglobal_value_options: [x]\ncommands: {push: [--force]}\n"},
		{"bad command option", "data/git.yml", "version: 1\ncommands: {push: [force]}\n"},
		{"missing table file", "data/tools.yml", "version: 1\ntools:\n  - {names: [rm], abbreviates: true, table: nope.yml, evidence: x}\n"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			fsys := fstest.MapFS{}
			for k, v := range good {
				fsys[k] = &fstest.MapFile{Data: []byte(v)}
			}
			fsys[tc.file] = &fstest.MapFile{Data: []byte(tc.data)}
			if err := New(fsys).Validate(); err == nil {
				t.Fatal("Validate accepted bad data")
			}
		})
	}
}

func TestTools(t *testing.T) {
	t.Parallel()
	got, err := testResolver().Tools()
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"git", "rm"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v want %v", got, want)
	}
}

func dirResolver() *Resolver {
	return New(fstest.MapFS{
		"data/tools.yml":    {Data: []byte("version: 1\ntools:\n  - {names: [git], abbreviates: true, table: git.yml, evidence: test}\n")},
		"data/git.yml":      {Data: []byte("version: 1\nglobal_value_options: [-C]\ncommon: [--help]\ncommands_dir: git\n")},
		"data/git/push.yml": {Data: []byte("version: 1\noptions: [--force, --force-with-lease, --mirror]\n")},
	})
}

func TestCommandsDirectory(t *testing.T) {
	t.Parallel()
	r := dirResolver()
	if err := r.Validate(); err != nil {
		t.Fatal(err)
	}
	args := []string{"-C", "x", "push", "--mirr"}
	got, certain := r.Session("git", args).Expand(3, "--mirr")
	if !reflect.DeepEqual(got, []string{"--mirror"}) || !certain {
		t.Fatalf("got %v, %v", got, certain)
	}
	got, certain = r.Session("git", []string{"push", "--hel"}).Expand(1, "--hel")
	if !reflect.DeepEqual(got, []string{"--help"}) || !certain {
		t.Fatalf("common option: got %v, %v", got, certain)
	}
	// Asked twice, the second answer comes from the cache.
	if r.Session("git", args) == nil {
		t.Fatal("second session is nil")
	}
}

func TestCommandsDirectoryRefusesOtherNames(t *testing.T) {
	t.Parallel()
	r := dirResolver()
	for _, cmd := range []string{"../tools", "nope", "Push", "push.yml", "a/b", ""} {
		if r.Session("git", []string{cmd, "--mirr"}) != nil {
			t.Errorf("command %q must give no session", cmd)
		}
	}
}

func TestCommandsDirectoryRejectsBadFiles(t *testing.T) {
	t.Parallel()
	base := func() fstest.MapFS {
		fs := fstest.MapFS{}
		for k, v := range dirResolver().fsys.(fstest.MapFS) {
			fs[k] = v
		}
		return fs
	}
	bad := map[string]string{
		"data/git/pull.yml":  "version: 1\noptions: [pull]\n",
		"data/git/Pull.yml":  "version: 1\noptions: [--pull]\n",
		"data/git/pull.txt":  "x",
		"data/git/fetch.yml": "version: 1\nunknown: 1\n",
	}
	for name, data := range bad {
		fs := base()
		fs[name] = &fstest.MapFile{Data: []byte(data)}
		if err := New(fs).Validate(); err == nil {
			t.Errorf("%s: Validate accepted it", name)
		}
	}
}
