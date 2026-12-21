package hosts

import "testing"

func dirs(existing ...string) func(string) bool {
	return func(p string) bool { return contains(existing, p) }
}

func TestSessionRootPrefersTheFolderTheHostNames(t *testing.T) {
	got := SessionRoot("/Users/me/snippets", "/Users/me/snippets/zaslon-public", "", dirs("/Users/me/snippets", "/Users/me/snippets/zaslon-public"))
	if got != "/Users/me/snippets" {
		t.Errorf("root %q", got)
	}
}

func TestSessionRootIgnoresAHostFolderThatDoesNotExistOrIsNotValid(t *testing.T) {
	transcript := "/Users/me/.claude/projects/-Users-me-snippets/abc.jsonl"
	for _, env := range []string{"/gone/away", "relative/dir", "/bad\ndir", "/"} {
		if got := SessionRoot(env, "/Users/me/snippets/zaslon-public", transcript, dirs("/Users/me/snippets")); got != "/Users/me/snippets" {
			t.Errorf("env %q: root %q", env, got)
		}
	}
}

// The owner's case: the call ran in a sub folder (or a worktree below the session folder).
func TestSessionRootIsDerivedFromTheTranscriptFolderAndChecked(t *testing.T) {
	transcript := "/Users/me/.claude/projects/-Users-me-workspace-snippets/abc.jsonl"
	cwd := "/Users/me/workspace/snippets/zaslon-public/internal"
	existing := dirs("/Users/me/workspace/snippets", "/Users/me/workspace/snippets/zaslon-public", cwd)
	if got := SessionRoot("", cwd, transcript, existing); got != "/Users/me/workspace/snippets" {
		t.Errorf("root %q", got)
	}
	if got := SessionRoot("", cwd, transcript, dirs(cwd)); got != "" {
		t.Errorf("a folder that is not on the disk must not be returned: %q", got)
	}
}

func TestSessionRootIsUnknownWhenNothingFits(t *testing.T) {
	existing := dirs("/tmp/scratch", "/tmp")
	cases := map[string]string{
		"no transcript":        "",
		"other project":        "/Users/me/.claude/projects/-Users-me-other/abc.jsonl",
		"not below a projects": "/Users/me/elsewhere/-tmp-scratch/abc.jsonl",
		"relative":             "projects/-tmp/abc.jsonl",
	}
	for name, transcript := range cases {
		if got := SessionRoot("", "/tmp/scratch", transcript, existing); got != "" {
			t.Errorf("%s: root %q", name, got)
		}
	}
}

func TestSlugReplacesEveryOtherCharacterLikeClaudeCode(t *testing.T) {
	if got := Slug("/Users/me/my.proj_x"); got != "-Users-me-my-proj-x" {
		t.Errorf("slug %q", got)
	}
}

// The window to raise is the session's, whatever folder the call runs in.
func TestVSCodeActionOpensTheSessionFolderNotTheCallFolder(t *testing.T) {
	env := map[string]string{"TERM_PROGRAM": "vscode"}
	h := resolver(t, env).Resolve(Input{SessionID: session, ProjectDir: "/Users/me/snippets"}, true)
	want := [][]string{
		open("/usr/bin/open", "-b", "com.microsoft.VSCode", "/Users/me/snippets"),
		open("/usr/bin/open", "vscode://anthropic.claude-code/open?session="+session),
	}
	if h.Open == nil || h.Open.Kind != "session" || len(h.Open.Steps) != 2 || h.Open.Steps[0][3] != want[0][3] {
		t.Fatalf("steps %+v", h.Open)
	}
	// Without a verified session folder no window is raised by path: only the app comes forward.
	none := resolver(t, env).Resolve(Input{SessionID: session}, true)
	if none.Open == nil || len(none.Open.Steps) != 1 || len(none.Open.Steps[0]) != 3 {
		t.Errorf("steps without a folder %+v", none.Open)
	}
}
