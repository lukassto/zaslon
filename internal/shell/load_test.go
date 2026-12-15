package shell

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"strings"
	"testing"
	"testing/fstest"
)

// TestEveryDataFileParses decodes each embedded data file strictly into its type.
func TestEveryDataFileParses(t *testing.T) {
	entries, err := fs.ReadDir(dataFS, dataDir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 6 {
		t.Fatalf("the data directory has %d files, want the 6 documented ones", len(entries))
	}
	if _, err := decodeStrict[Limits](dataFS, fileLimits); err != nil {
		t.Error(err)
	}
	if _, err := decodeStrict[notesFile](dataFS, fileNotes); err != nil {
		t.Error(err)
	}
	if _, err := decodeStrict[wrappersFile](dataFS, fileWrappers); err != nil {
		t.Error(err)
	}
	if _, err := decodeStrict[interpretersFile](dataFS, fileInterpreters); err != nil {
		t.Error(err)
	}
	if _, err := decodeStrict[commandsFile](dataFS, fileCommands); err != nil {
		t.Error(err)
	}
	if _, err := decodeStrict[windowsFile](dataFS, fileWindows); err != nil {
		t.Error(err)
	}
}

func TestDefaultsMatchPublicConstants(t *testing.T) {
	lim := testLimits()
	if lim.MaxInput != MaxInput || lim.MaxCommands != MaxCommands || lim.MaxReason != MaxReason {
		t.Errorf("data limits %+v differ from the exported constants", lim)
	}
}

// TestDefaultTablesAreComplete pins the shipped tables to what the package
// comment promises, so a deleted entry cannot go unnoticed.
func TestDefaultTablesAreComplete(t *testing.T) {
	cfg := sharedAnalyzer().cfg
	for _, name := range []string{
		"sudo", "doas", "env", "nohup", "time", "timeout", "nice", "ionice", "stdbuf",
		"command", "builtin", "exec", "setsid", "chroot", "flock", "busybox", "xargs",
	} {
		if _, ok := cfg.wrappers[name]; !ok {
			t.Errorf("wrapper %q is missing", name)
		}
	}
	for _, name := range []string{"python3", "node", "perl", "ruby", "php", "lua", "osascript", "awk", "gawk"} {
		if cfg.interps.lookup(name) == "" {
			t.Errorf("interpreter %q is missing", name)
		}
	}
	for _, name := range []string{"bash", "sh", "zsh", "eval", "trap", "ssh", "docker", "kubectl", "find", "watch", "su"} {
		if _, ok := cfg.cmds.followers[name]; !ok {
			t.Errorf("follower %q is missing", name)
		}
	}
}

// TestNoteConstantsAreRequired makes sure requiredNotes lists every noteID
// constant of note_ids.go, and that the catalogue has no other entry.
func TestNoteConstantsAreRequired(t *testing.T) {
	f, err := parser.ParseFile(token.NewFileSet(), "note_ids.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	declared := map[string]bool{}
	ast.Inspect(f, func(n ast.Node) bool {
		if vs, ok := n.(*ast.ValueSpec); ok && len(vs.Values) == 1 {
			if lit, ok := vs.Values[0].(*ast.BasicLit); ok {
				declared[strings.Trim(lit.Value, `"`)] = true
			}
		}
		return true
	})
	listed := map[string]bool{}
	for _, id := range requiredNotes() {
		listed[string(id)] = true
	}
	if len(declared) != len(listed) || len(declared) == 0 {
		t.Fatalf("%d constants, %d listed ids", len(declared), len(listed))
	}
	for id := range declared {
		if !listed[id] {
			t.Errorf("note id %q is declared but not required", id)
		}
	}
	if got := len(sharedAnalyzer().cfg.notes); got != len(listed) {
		t.Errorf("the catalogue has %d notes, want %d", got, len(listed))
	}
}

func TestZeroAnalyzerFailsClosed(t *testing.T) {
	for _, az := range []*Analyzer{nil, {}} {
		a := az.Analyze("ls")
		if !a.Unparseable || !a.Dynamic || len(a.Notes) != 1 {
			t.Errorf("a zero Analyzer must fail closed: %+v", a)
		}
		if az.Limits() != (Limits{}) {
			t.Error("a zero Analyzer has no limits")
		}
	}
}

func TestConvenienceAnalyzeMatchesAnalyzer(t *testing.T) {
	src := "sudo rm -rf /tmp/x # reason: test"
	got, want := Analyze(src), sharedAnalyzer().Analyze(src)
	if len(got.Commands) != 1 || got.Commands[0].Name != "rm" || got.Reason != "test" {
		t.Errorf("Analyze = %+v", got)
	}
	if got.Commands[0].Raw != want.Commands[0].Raw || len(got.Notes) != len(want.Notes) {
		t.Errorf("Analyze and Analyzer.Analyze differ: %+v %+v", got, want)
	}
}

// mutate returns a copy of the embedded data with one file replaced.
func mutate(t *testing.T, name, content string) fs.FS {
	t.Helper()
	out := fstest.MapFS{}
	entries, err := fs.ReadDir(dataFS, dataDir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		raw, err := fs.ReadFile(dataFS, dataDir+"/"+e.Name())
		if err != nil {
			t.Fatal(err)
		}
		out[dataDir+"/"+e.Name()] = &fstest.MapFile{Data: raw}
	}
	if content == "" {
		delete(out, dataDir+"/"+name)
	} else {
		out[dataDir+"/"+name] = &fstest.MapFile{Data: []byte(content)}
	}
	return out
}
