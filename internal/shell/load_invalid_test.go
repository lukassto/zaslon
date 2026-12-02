package shell

import (
	"io/fs"
	"strings"
	"testing"
)

// TestMalformedDataIsRejected feeds broken variants of every data file to the
// loader. Each must fail with a message that names the problem.
func TestMalformedDataIsRejected(t *testing.T) {
	notesOK := func(extra string) string {
		raw, err := fs.ReadFile(dataFS, dataDir+"/"+fileNotes)
		if err != nil {
			t.Fatal(err)
		}
		return string(raw) + extra
	}
	cases := []struct{ name, file, content, want string }{
		{"missing file", fileLimits, "", "read limits.yml"},
		{"unknown limit key", fileLimits, "max_input: 1\nbogus: 2\n", "bogus"},
		{"zero limit", fileLimits, "max_input: 0\n", "must be positive"},
		{"not yaml", fileNotes, "notes: [", "decode notes.yml"},
		{"unknown note id", fileNotes, notesOK("  surplus: text\n"), "unknown note id"},
		{"unknown placeholder", fileNotes, strings.Replace(notesOK(""), "{max_commands}", "{nope}", 1), "unknown placeholder"},
		{"unclosed brace", fileNotes, strings.Replace(notesOK(""), "{max_commands}", "{max_commands", 1), "unclosed brace"},
		{"stray brace", fileNotes, strings.Replace(notesOK(""), "{max_commands}", "x}", 1), "stray closing brace"},
		{"missing note", fileNotes, "notes:\n  syntax_error: x\n", "missing or empty"},
		{"unknown wrapper key", fileWrappers, "wrappers:\n  sudo:\n    bogus: 1\n", "bogus"},
		{"no wrappers", fileWrappers, "wrappers: {}\n", "no wrappers"},
		{"bad flag", fileWrappers, "wrappers:\n  sudo:\n    with_arg: [u]\n", "malformed entry"},
		{"duplicate flag", fileWrappers, "wrappers:\n  sudo:\n    with_arg: [-u, -u]\n", "duplicate entry"},
		{"negative positional", fileWrappers, "wrappers:\n  sudo:\n    positional: -1\n", "negative"},
		{"dynamic flags without note", fileWrappers, "wrappers:\n  env:\n    dynamic_flags: [-S]\n", "belong together"},
		{"unknown dynamic note", fileWrappers, "wrappers:\n  env:\n    dynamic_flags: [-S]\n    dynamic_note: nope\n", "not in the notes catalogue"},
		{"bad wrapper name", fileWrappers, "wrappers:\n  \"a b\": {}\n", "malformed wrapper name"},
		{"no interpreters", fileInterpreters, "interpreters: {}\n", "no interpreters"},
		{"interpreter without code", fileInterpreters, "interpreters:\n  x: {}\n", "never yields code"},
		{"alias of unknown", fileInterpreters, "interpreters:\n  x:\n    flags: [-c]\naliases:\n  y: z\n", "unknown interpreter"},
		{"bad file flag", fileInterpreters, "interpreters:\n  x:\n    flags: [-c]\n    file_flag: f\n", "malformed file_flag"},
		{"unknown follower kind", fileCommands, "followers:\n  nope: [x]\n", "unknown kind"},
		{"follower twice", fileCommands, "followers:\n  eval: [x]\n  trap: [x]\n", "more than one kind"},
		{"empty followers", fileCommands, "followers: {}\n", "table is empty"},
		{"unknown commands key", fileCommands, "bogus: 1\n", "bogus"},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			_, err := newFromFS(mutate(t, tt.file, tt.content), Options{})
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("err = %v, want it to contain %q", err, tt.want)
			}
		})
	}
}

// TestIncompleteCommandTablesAreRejected removes one required list at a time
// from commands.yml, starting from a valid minimal file.
func TestIncompleteCommandTablesAreRejected(t *testing.T) {
	base := map[string]string{
		"followers": "followers: {eval: [eval]}\n",
		"ssh":       "ssh: {opts_with_arg: [-p]}\n",
		"su":        "su: {command_flags: [-c]}\n",
		"container": "container: {exec_subcommands: [exec], nested_subcommands: [compose], compose_subcommand: compose}\n",
		"docker":    "docker: {global_opts: [-H], compose_global_opts: [-f], run_opts: [-e], entrypoint_opt: --entrypoint}\n",
		"kube":      "kube: {global_opts: [-n], exec_opts: [-c]}\n",
		"find":      "find: {exec_flags: [-exec], terminators: [\";\"]}\n",
		"watch":     "watch: {exec_flags: [-x]}\n",
	}
	assemble := func(skip string) string {
		var sb strings.Builder
		for key, text := range base {
			if key != skip {
				sb.WriteString(text)
			}
		}
		return sb.String()
	}
	if _, err := newFromFS(mutate(t, fileCommands, assemble("")), Options{}); err != nil {
		t.Fatalf("the minimal file must load: %v", err)
	}
	for key := range base {
		if _, err := newFromFS(mutate(t, fileCommands, assemble(key)), Options{}); err == nil {
			t.Errorf("without %s the file must be rejected", key)
		}
	}
}
