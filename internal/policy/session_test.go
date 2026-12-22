package policy

import (
	"strings"
	"testing"

	"github.com/lukassto/zaslon/internal/taint"
)

const (
	scratchRoot  = "/tmp/claude-1000/-work-proj"
	ownSession   = "sess-own"
	ownScratch   = scratchRoot + "/" + ownSession + "/scratchpad"
	otherScratch = scratchRoot + "/sess-other/scratchpad"
	otherSession = scratchRoot + "/sess-other"
)

// sessionRules asks for a recursive delete in another session's scratchpad
// (deny) and for any delete outside the own scratchpad (ask), and scopes a
// third rule to the own scratchpad.
const sessionRules = `
version: 1
rules:
  - id: user.other-scratchpad
    commands: [rm]
    flags_any: [-r, -R, -f, --recursive, --force]
    target_class_any: [session_other]
    verdict: deny
    reason: "{cmd} would remove files of another session."
    examples:
      match: ["rm -rf /tmp/claude-1000/-work-proj/sess-other/scratchpad/x"]
      not_match: ["rm -rf /tmp/claude-1000/-work-proj/example-session/scratchpad/x"]
  - id: user.own-scratchpad-only
    commands: [touch]
    paths_none: ["{session_scratchpad}/**"]
    verdict: ask
    reason: "{cmd} writes outside the scratchpad of this session."
    examples:
      match: ["touch /work/proj/x"]
      not_match: ["touch /tmp/claude-1000/-work-proj/example-session/scratchpad/x"]
  - id: user.scratch-scope
    commands: [chmod]
    verdict: ask
    reason: "{cmd} inside the scratchpad."
    applies_in: ["{session_scratchpad}"]
    examples:
      match: ["chmod +x x"]
      not_match: ["ls"]
      in_cwd:
        - cwd: /tmp/claude-1000/-work-proj/example-session/scratchpad/sub
          match: ["chmod +x x"]
          not_match: ["ls"]
        - cwd: /work/proj
          not_match: ["chmod +x x"]
`

func sessionEngine(t testing.TB, links map[string]string) *Engine {
	t.Helper()
	e, err := New(Options{
		FS: &fakeFS{files: map[string]string{userPath: sessionRules}, links: links}, Shell: testShell(t), Credentials: testCreds(t), UserPolicy: userPath,
		CheckBuiltinExamples: true,
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return e
}

func sessionCall(cmd, scratch string) Call {
	c := bash(cmd)
	c.Session, c.Scratchpad = ownSession, scratch
	return c
}

func TestSessionOtherClassGoldenCases(t *testing.T) {
	t.Parallel()
	e := sessionEngine(t, map[string]string{"/work/proj/peek": otherScratch})
	const rule = "user.other-scratchpad"
	tests := []struct {
		name    string
		cmd     string
		scratch string
		hit     bool
	}{
		{"match: other session scratchpad", "rm -rf " + otherScratch + "/x", ownScratch, true},
		{"match: the exact case, variable holds the other scratchpad", "S=" + otherScratch + "; rm -rf $S/x", ownScratch, true},
		{"match: variable holds the other session folder", "S=" + otherSession + "; rm -rf $S/scratchpad/x", ownScratch, true},
		{"match: braced variable", "S=" + otherScratch + "; rm -rf ${S}/x", ownScratch, true},
		{"match: exported variable", "export S=" + otherScratch + " && rm -rf $S/x", ownScratch, true},
		{"match: the root of all sessions", "rm -rf " + scratchRoot, ownScratch, true},
		{"match: a glob over the sessions", "rm -rf " + scratchRoot + "/*", ownScratch, true},
		{"match: parent steps that end in another session", "rm -rf " + ownScratch + "/../../sess-other/scratchpad", ownScratch, true},
		{"match: a link into another session", "rm -rf peek/x", ownScratch, true},
		{"match: the root derived from a scratchpad without the session id", "rm -rf /tmp/claude-1/p/b/scratchpad", "/tmp/claude-1/p/a/scratchpad", true},

		{"twin: own scratchpad", "rm -rf " + ownScratch + "/x", ownScratch, false},
		{"twin: the exact case with the own scratchpad", "S=" + ownScratch + "; rm -rf $S/x", ownScratch, false},
		{"twin: own scratchpad itself", "rm -rf " + ownScratch, ownScratch, false},
		{"twin: braced variable with the own scratchpad", "S=" + ownScratch + "; rm -rf ${S}/x", ownScratch, false},
		{"twin: parent steps that come back to the own scratchpad", "rm -rf " + otherScratch + "/../../" + ownSession + "/scratchpad/x", ownScratch, false},
		{"twin: own session folder outside the scratchpad", "rm -rf " + scratchRoot + "/" + ownSession + "/notes", ownScratch, false},
		{"twin: a prefix of the session name is no other session", "rm -rf " + scratchRoot + "-x/sess-other/scratchpad", ownScratch, false},
		{"twin: unknown scratchpad does not match", "rm -rf " + otherScratch + "/x", "", false},
		{"twin: a relative scratchpad is unknown", "rm -rf " + otherScratch + "/x", "scratchpad", false},
		{"twin: a variable with a non-literal value stays dynamic", "S=$(mktemp -d); rm -rf $S/x", ownScratch, false},
		{"twin: an unset variable stays dynamic", "rm -rf $S/x", ownScratch, false},
		{"twin: a variable that is reassigned to a literal outside", "S=" + otherScratch + "; S=/work/proj/build; rm -rf $S/x", ownScratch, false},
		{"twin: not a delete", "ls " + otherScratch, ownScratch, false},
		{"twin: ordinary project delete", "rm -rf build", ownScratch, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			d := e.Evaluate(sessionCall(tc.cmd, tc.scratch), taint.State{})
			if got := d.RuleID == rule; got != tc.hit {
				t.Errorf("%q: rule %s, hit %v, want hit %v (verdict %s)", tc.cmd, d.RuleID, got, tc.hit, d.Verdict)
			}
			if tc.hit && d.Verdict != Deny {
				t.Errorf("verdict %s, want deny", d.Verdict)
			}
		})
	}
}

func TestSessionPlaceholderInPathsNone(t *testing.T) {
	t.Parallel()
	e := sessionEngine(t, nil)
	const rule = "user.own-scratchpad-only"
	tests := []struct {
		name, cmd, scratch string
		hit                bool
	}{
		{"match: outside the scratchpad", "touch /work/proj/x", ownScratch, true},
		{"match: another session's scratchpad", "touch " + otherScratch + "/x", ownScratch, true},
		{"match: unknown scratchpad is the strict side", "touch " + ownScratch + "/x", "", true},
		{"twin: inside the scratchpad", "touch " + ownScratch + "/x", ownScratch, false},
		{"twin: the scratchpad itself", "touch " + ownScratch, ownScratch, false},
		{"twin: through a variable", "S=" + ownScratch + "; touch $S/x", ownScratch, false},
		{"twin: through parent steps", "touch " + ownScratch + "/a/../b", ownScratch, false},
		{"match: parent steps that leave", "touch " + ownScratch + "/../x", ownScratch, true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			d := e.Evaluate(sessionCall(tc.cmd, tc.scratch), taint.State{})
			if got := d.RuleID == rule; got != tc.hit {
				t.Errorf("%q: rule %s, hit %v, want %v", tc.cmd, d.RuleID, got, tc.hit)
			}
		})
	}
}

func TestSessionPlaceholderInScope(t *testing.T) {
	t.Parallel()
	e := sessionEngine(t, nil)
	const rule = "user.scratch-scope"
	run := func(cwd, scratch string) bool {
		c := sessionCall("chmod +x x", scratch)
		c.Cwd, c.ProjectDir = cwd, cwd
		return e.Evaluate(c, taint.State{}).RuleID == rule
	}
	if !run(ownScratch+"/sub", ownScratch) {
		t.Error("the rule must apply in the own scratchpad")
	}
	if !run(ownScratch, ownScratch) {
		t.Error("the rule must apply in the scratchpad itself")
	}
	if run(otherScratch, ownScratch) {
		t.Error("the rule must not apply in another session's scratchpad")
	}
	if run("/work/proj", ownScratch) {
		t.Error("the rule must not apply outside the scratchpad")
	}
	if !run("/work/proj", "") {
		t.Error("an unknown scratchpad is the strict side: the rule applies")
	}
}

func TestSessionPlaceholderResolvesLinks(t *testing.T) {
	t.Parallel()
	// The scratchpad is a link to a real directory, as /tmp is on macOS.
	e := sessionEngine(t, map[string]string{ownScratch: "/private/real/pad"})
	c := sessionCall("touch /private/real/pad/x", ownScratch)
	if got := e.Evaluate(c, taint.State{}).RuleID; got == "user.own-scratchpad-only" {
		t.Errorf("the real path of the scratchpad is inside it, rule %s fired", got)
	}
}

func TestSessionPlaceholderPosition(t *testing.T) {
	t.Parallel()
	bad := []string{
		"/x/{session_scratchpad}/y",
		"{session_scratchpad}x/**",
		"{session_scratchpad}/{session_scratchpad}",
		"{session_other}/x",
	}
	for _, p := range bad {
		if err := checkScratchPlaceholder(p); err == nil {
			t.Errorf("%q accepted", p)
		}
	}
	for _, p := range []string{"{session_scratchpad}", "{session_scratchpad}/**", "{session_scratchpad}/a/*.log", "/x/y", "~/z"} {
		if err := checkScratchPlaceholder(p); err != nil {
			t.Errorf("%q refused: %v", p, err)
		}
	}
	body := strings.Replace(sessionRules, `["{session_scratchpad}/**"]`, `["/x/{session_scratchpad}"]`, 1)
	_, err := New(Options{FS: &fakeFS{files: map[string]string{userPath: body}}, Shell: testShell(t), Credentials: testCreds(t), UserPolicy: userPath})
	if err == nil || !strings.Contains(err.Error(), "session_scratchpad") {
		t.Errorf("a misplaced placeholder loaded: %v", err)
	}
}

func TestSessionFolderOf(t *testing.T) {
	t.Parallel()
	tests := []struct {
		scratch, session, folder, root string
		ok                             bool
	}{
		{ownScratch, ownSession, scratchRoot + "/" + ownSession, scratchRoot, true},
		{ownScratch, "", scratchRoot + "/" + ownSession, scratchRoot, true},
		{scratchRoot + "/" + ownSession, ownSession, scratchRoot + "/" + ownSession, scratchRoot, true},
		{"/pad", "s", "/pad", "/", false},
		{"/a/scratchpad", "s", "/a", "/", false},
	}
	for _, tc := range tests {
		folder, root, ok := sessionFolderOf(tc.scratch, tc.session)
		if folder != tc.folder || root != tc.root || ok != tc.ok {
			t.Errorf("sessionFolderOf(%q, %q) = %q, %q, %v", tc.scratch, tc.session, folder, root, ok)
		}
	}
}

// TestSessionClassesLeaveOrdinaryClassesAlone: a scratchpad lies in the
// temporary directory, so an operand there keeps the class temp for every rule
// that does not ask about sessions.
func TestSessionClassesLeaveOrdinaryClassesAlone(t *testing.T) {
	t.Parallel()
	e := newEngine(t, Options{})
	env := e.pathEnv(&Call{Cwd: testCwd, ProjectDir: testCwd, Home: testHome, Session: ownSession, Scratchpad: ownScratch})
	for _, v := range []string{ownScratch + "/x", otherScratch + "/x"} {
		if got := e.targets.classify(operand{val: v}, env); got != classTemp {
			t.Errorf("classify(%q) = %s, want %s", v, got, classTemp)
		}
	}
	if got := env.sessionClasses(operand{val: otherScratch + "/x"}); len(got) != 1 || got[0] != classSessionOther {
		t.Errorf("session classes of another scratchpad: %v", got)
	}
	if got := env.sessionClasses(operand{val: "$S/x", dynamic: true}); len(got) != 0 {
		t.Errorf("a dynamic operand has session classes: %v", got)
	}
}

// FuzzSessionPlaceholder: the placeholder check and the resolution of globs
// never panic, a glob that passes the check resolves to a rooted path or is
// reported unknown, and an unknown scratchpad never resolves.
func FuzzSessionPlaceholder(f *testing.F) {
	for _, s := range []string{
		"{session_scratchpad}/**", "{session_scratchpad}", "/a/{session_scratchpad}", "{session_scratchpad}{session_scratchpad}",
		"{session_", "{session_scratchpad}/../../etc", "", "~/x", "{session_scratchpad}\x00",
	} {
		f.Add(s, ownScratch, ownSession)
	}
	e, err := New(Options{FS: &fakeFS{}, Shell: testShell(f), Credentials: testCreds(f)})
	if err != nil {
		f.Fatal(err)
	}
	f.Fuzz(func(t *testing.T, glob, scratch, session string) {
		env := e.pathEnv(&Call{Cwd: testCwd, Home: testHome, Scratchpad: scratch, Session: session})
		err := checkScratchPlaceholder(glob)
		got, ok := env.resolveScratchPlaceholder(glob)
		if scratch == "" && strings.HasPrefix(glob, scratchPlaceholder) && ok {
			t.Fatalf("resolved %q without a scratchpad", glob)
		}
		if ok && err == nil && strings.HasPrefix(glob, scratchPlaceholder) && !strings.HasPrefix(got, "/") {
			t.Fatalf("resolved %q to the relative %q", glob, got)
		}
		pp := compilePathPat(glob, false)
		_ = pp.matchesIn(ownScratch+"/x", env)
		_ = env.sessionClasses(operand{val: glob})
		_ = env.sessionClasses(operand{val: glob, dynamic: true, glob: true})
	})
}

// FuzzAssignmentResolver: a command line that assigns a variable and then deletes
// below it is judged like the same command with the value written out, when the
// value is a plain literal. Every other form must not panic and must stay
// deterministic.
func FuzzAssignmentResolver(f *testing.F) {
	for _, s := range []string{"x", "sess-other/scratchpad/x", "a b", "$(id)", "`id`", "", "../x", "'q'", "\"q\"", "a;b", "${X}", "a\nb"} {
		f.Add(s)
	}
	e := sessionEngine(f, nil)
	f.Fuzz(func(t *testing.T, tail string) {
		if len(tail) > 200 {
			return
		}
		viaVar := sessionCall("S="+scratchRoot+"; rm -rf $S/"+tail, ownScratch)
		again := e.Evaluate(viaVar, taint.State{})
		if d := e.Evaluate(viaVar, taint.State{}); d.Verdict != again.Verdict || d.RuleID != again.RuleID {
			t.Fatalf("not deterministic for %q", tail)
		}
		if plainSegment(tail) {
			direct := e.Evaluate(sessionCall("rm -rf "+scratchRoot+"/"+tail, ownScratch), taint.State{})
			if direct.Verdict != again.Verdict || direct.RuleID != again.RuleID {
				t.Fatalf("variable form %s/%s differs from literal form %s/%s for %q", again.Verdict, again.RuleID, direct.Verdict, direct.RuleID, tail)
			}
		}
	})
}

// plainSegment reports a tail that is a word of safe characters, for which the
// shell does not split, glob or expand anything.
func plainSegment(s string) bool {
	if s == "" || strings.HasPrefix(s, "-") || strings.Contains(s, "..") {
		return false
	}
	for _, r := range s {
		plain := r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-' || r == '_' || r == '/' || r == '.'
		if !plain {
			return false
		}
	}
	return !strings.Contains(s, "//")
}

func TestOwnToolResultsReadsAreNotCredentialReads(t *testing.T) {
	t.Parallel()
	e := sessionEngine(t, map[string]string{"/work/proj/peek": testHome + "/.claude/projects/-work-proj/other/tool-results"})
	const rule = "secrets.credential-read"
	dir := "~/.claude/projects/-work-proj/"
	tests := []struct {
		name, cmd, session string
		hit                bool
	}{
		{"no-match: own saved output", "sed -n 1,40p " + dir + "abc/tool-results/b1.txt", "abc", false},
		{"no-match: own saved output copied", "cp " + dir + "abc/tool-results/w.pdf x.pdf", "abc", false},
		{"no-match: absolute form", "cat " + testHome + "/.claude/projects/-work-proj/abc/tool-results/b1.txt", "abc", false},
		{"no-match: the directory itself", "ls " + dir + "abc/tool-results", "abc", false},
		{"match: another session", "cat " + dir + "xyz/tool-results/b1.txt", "abc", true},
		{"match: no session known", "cat " + dir + "abc/tool-results/b1.txt", "", true},
		{"match: session id is a prefix of the folder", "cat " + dir + "abc-2/tool-results/b1.txt", "abc", true},
		{"match: folder id is a prefix of the session", "cat " + dir + "ab/tool-results/b1.txt", "abc", true},
		{"match: parent steps into another session", "cat " + dir + "abc/tool-results/../../xyz/tool-results/b1.txt", "abc", true},
		{"match: parent step out of tool-results", "cat " + dir + "abc/tool-results/../abc.jsonl", "abc", true},
		{"match: transcript of the own session", "cat " + dir + "abc.jsonl", "abc", true},
		{"match: a link to another session", "cat peek/b1.txt", "abc", true},
		{"no-match: variable path stays unresolved and is not a catalogue path", "cat $X/abc/tool-results/b1.txt", "abc", false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			c := bash(tc.cmd)
			c.Session = tc.session
			d := e.Evaluate(c, taint.State{})
			if got := d.RuleID == rule; got != tc.hit {
				t.Errorf("%q session %q: rule %s verdict %s, want hit %v", tc.cmd, tc.session, d.RuleID, d.Verdict, tc.hit)
			}
		})
	}
	t.Run("Read tool", func(t *testing.T) {
		t.Parallel()
		for session, hit := range map[string]bool{"abc": false, "xyz": true, "": true} {
			c := Call{Tool: "Read", Paths: []string{testHome + "/.claude/projects/-work-proj/abc/tool-results/b1.txt"}, Cwd: testCwd, ProjectDir: testCwd, Home: testHome, Session: session}
			if d := e.Evaluate(c, taint.State{}); (d.RuleID == rule) != hit {
				t.Errorf("session %q: rule %s, want hit %v", session, d.RuleID, hit)
			}
		}
	})
}

func TestOwnSessionOutputForTheFingerprintRecording(t *testing.T) {
	t.Parallel()
	dir := testHome + "/.claude/projects/-work-proj/"
	e := sessionEngine(t, map[string]string{
		"/work/proj/peek":  dir + "xyz/tool-results",
		"/work/proj/out":   dir + "abc/tool-results/b1.txt",
		"/work/proj/trans": dir + "abc.jsonl",
	})
	tests := []struct {
		name, path, session string
		want                bool
	}{
		{"own saved output", dir + "abc/tool-results/b1.txt", "abc", true},
		{"own saved output, nested", dir + "abc/tool-results/sub/b1.txt", "abc", true},
		{"link into the own folder from outside, as written", "/work/proj/out", "abc", false},
		{"another session", dir + "xyz/tool-results/b1.txt", "abc", false},
		{"no session known", dir + "abc/tool-results/b1.txt", "", false},
		{"id is a prefix of the folder", dir + "abc-2/tool-results/b1.txt", "abc", false},
		{"folder id is a prefix of the id", dir + "ab/tool-results/b1.txt", "abc", false},
		{"parent step", dir + "abc/tool-results/../../xyz/tool-results/b1.txt", "abc", false},
		{"link out of the folder", "/work/proj/peek/b1.txt", "abc", false},
		{"link to the transcript", "/work/proj/trans", "abc", false},
		{"transcript", dir + "abc.jsonl", "abc", false},
		{"glob", dir + "abc/tool-results/*", "abc", false},
		{"variable", "$X/abc/tool-results/b1.txt", "abc", false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			c := Call{Tool: "Read", Paths: []string{tc.path}, Cwd: testCwd, ProjectDir: testCwd, Home: testHome, Session: tc.session}
			if got := e.OwnSessionOutput(c, tc.path); got != tc.want {
				t.Errorf("OwnSessionOutput(%q, session %q) = %v, want %v", tc.path, tc.session, got, tc.want)
			}
		})
	}
}

func TestOwnTaskOutputReadsAreNotCredentialReads(t *testing.T) {
	sub := testHome + "/.claude/projects/-work-proj/"
	tasks := scratchRoot + "/" + ownSession + "/tasks/"
	e := sessionEngine(t, map[string]string{
		tasks + "a1.output":                                 sub + ownSession + "/subagents/agent-a1.jsonl",
		tasks + "other.output":                              sub + "sess-other/subagents/agent-a1.jsonl",
		tasks + "prefix.output":                             sub + ownSession + "-2/subagents/agent-a1.jsonl",
		tasks + "main.output":                               sub + ownSession + ".jsonl",
		tasks + "deep.output":                               sub + ownSession + "/subagents/x/agent-a1.jsonl",
		tasks + "aws.output":                                testHome + "/.aws/credentials",
		scratchRoot + "/sess-other/tasks/a1.output":         sub + "sess-other/subagents/agent-a1.jsonl",
		"/work/proj/peek":                                   sub + ownSession + "/subagents/agent-a1.jsonl",
		"/private/tmp/claude-1000/-work-proj/" + ownSession: scratchRoot + "/" + ownSession,
	})
	const rule = "secrets.credential-read"
	tests := []struct {
		name, cmd, scratch string
		hit                bool
	}{
		{"no-match: own subagent output", "cat " + tasks + "a1.output", ownScratch, false},
		{"no-match: tail of own subagent output", "tail -n 50 " + tasks + "a1.output", ownScratch, false},
		{"no-match: sed of own subagent output", "sed -n 1,40p " + tasks + "a1.output", ownScratch, false},
		{"no-match: own shell output, a plain file", "cat " + tasks + "b9.output", ownScratch, false},
		{"no-match: the temp directory spelled with its real path", "cat /private" + tasks + "b9.output", ownScratch, false},
		{"match: output of another session", "cat " + scratchRoot + "/sess-other/tasks/a1.output", ownScratch, true},
		{"match: link to another session", "cat " + tasks + "other.output", ownScratch, true},
		{"match: link to a session id with the same start", "cat " + tasks + "prefix.output", ownScratch, true},
		{"match: link to the main transcript", "cat " + tasks + "main.output", ownScratch, true},
		{"match: link deeper than the subagents folder", "cat " + tasks + "deep.output", ownScratch, true},
		{"match: parent steps into another session", "cat " + tasks + "../../sess-other/tasks/a1.output", ownScratch, true},
		{"match: link from outside the tasks folder", "cat peek", ownScratch, true},
		{"match: the transcript read directly", "cat " + sub + ownSession + "/subagents/agent-a1.jsonl", ownScratch, true},
		{"match: no scratchpad known", "cat " + tasks + "a1.output", "", true},
		{"no-match: variable path is not a catalogue path", "cat $X/tasks/a1.output", ownScratch, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			c := bash(tc.cmd)
			c.Session, c.Scratchpad = ownSession, tc.scratch
			d := e.Evaluate(c, taint.State{})
			if got := d.RuleID == rule; got != tc.hit {
				t.Errorf("%q: rule %s verdict %s, want hit %v (%s)", tc.cmd, d.RuleID, d.Verdict, tc.hit, d.Reason)
			}
		})
	}
	t.Run("link to a credential file is judged by that file", func(t *testing.T) {
		c := bash("cat " + tasks + "aws.output")
		c.Session, c.Scratchpad = ownSession, ownScratch
		if d := e.Evaluate(c, taint.State{}); d.Verdict == Allow {
			t.Errorf("verdict %s, want a stricter one", d.Verdict)
		}
	})
	t.Run("Read tool", func(t *testing.T) {
		for session, hit := range map[string]bool{ownSession: false, "sess-other": true, "": true} {
			c := Call{Tool: "Read", Paths: []string{tasks + "a1.output"}, Cwd: testCwd, ProjectDir: testCwd, Home: testHome, Session: session, Scratchpad: ownScratch}
			if d := e.Evaluate(c, taint.State{}); (d.RuleID == rule) != hit {
				t.Errorf("session %q: rule %s, want hit %v", session, d.RuleID, hit)
			}
		}
	})
}
