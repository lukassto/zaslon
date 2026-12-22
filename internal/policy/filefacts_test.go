package policy

import (
	"context"
	"errors"
	"io/fs"
	"strings"
	"testing"
	"time"

	"github.com/lukassto/zaslon/internal/ctxfacts"
	"github.com/lukassto/zaslon/internal/taint"
)

// factRules declares a time window and a switch, and uses them: a
// relaxation for the window, an escalation for the switch.
const factRules = `
version: 1
file_facts:
  - name: window_deploy
    path: ~/.config/toolbox/window/deploy.json
    when:
      - scope == deploy
      - opened_at <= now < expires_at
      - expires_at - opened_at <= 14460
  - name: switch_strict
    path: ~/.config/toolbox/switch.json
    for_subagents: true
    when: [strict]
rules:
  - id: user.deploy-tool
    commands: [deploy-tool]
    flags_none: [--help]
    verdict: ask
    reason: "deploy-tool changes real infrastructure."
    context: {window_deploy: true}
    relax_to: allow
    examples:
      match: ["deploy-tool plan.json"]
      not_match: ["deploy-tool --help"]
      in_agent:
        - agent: subagent
          match: ["deploy-tool plan.json"]
  - id: user.install
    commands: [pnpm]
    words: [add]
    verdict: allow
    reason: "Installs go through the dependency gate."
    context: {switch_strict: true}
    escalate_to: ask
    examples:
      match: ["pnpm add left-pad"]
      not_match: ["pnpm list"]
`

const (
	windowPath = "/home/u/.config/toolbox/window/deploy.json"
	switchPath = "/home/u/.config/toolbox/switch.json"
	factUID    = 501
)

// factFile is one file of the fake machine.
type factFile struct {
	body string
	meta ctxfacts.FileMeta
	err  error
}

func ownFile(body string) factFile {
	return factFile{body: body, meta: ctxfacts.FileMeta{Regular: true, Size: int64(len(body)), Perm: 0o600, Owner: factUID}}
}

func factProbes(files map[string]factFile, now time.Time) *ctxfacts.Probes {
	return &ctxfacts.Probes{
		// The machine of these tests has no git, no variables and no files besides
		// the fact files: a probe that runs for another rule finds nothing.
		Run:      func(context.Context, string, string, ...string) ([]byte, error) { return nil, errors.New("no process") },
		Getenv:   func(string) string { return "" },
		ReadFile: func(string) ([]byte, error) { return nil, fs.ErrNotExist },
		Exists:   func(string) bool { return false },
		IsDir:    func(string) bool { return false },
		Geteuid:  func() int { return factUID },
		Now:      func() time.Time { return now },
		ReadFact: func(p string, _ int64) ([]byte, ctxfacts.FileMeta, error) {
			f, ok := files[p]
			if !ok {
				return nil, ctxfacts.FileMeta{}, fs.ErrNotExist
			}
			return []byte(f.body), f.meta, f.err
		},
	}
}

func factEngine(t *testing.T, policyFiles map[string]string, files map[string]factFile, now time.Time) *Engine {
	t.Helper()
	e, err := New(Options{
		FS: &fakeFS{files: policyFiles}, Shell: testShell(t), Credentials: testCreds(t),
		UserPolicy: userPath, Context: factProbes(files, now), Now: func() time.Time { return now }, Home: testHome,
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return e
}

var factNow = time.Unix(1000, 0)

const openWindow = `{"scope":"deploy","opened_at":900,"expires_at":1100}`

func TestFileFactRelaxesOnlyForASoundOpenWindow(t *testing.T) {
	t.Parallel()
	bad := ownFile(openWindow)
	notMine := bad
	notMine.meta.Owner = 0
	shared := bad
	shared.meta.Perm = 0o664
	link := bad
	link.meta.Regular = false
	huge := bad
	huge.meta.Size = 1 << 40
	tests := []struct {
		name string
		file map[string]factFile
		now  time.Time
		call Call
		want Verdict
	}{
		{"open window relaxes", map[string]factFile{windowPath: ownFile(openWindow)}, factNow, bash("deploy-tool plan.json"), Allow},
		{"benign twin: another command stays as it was", map[string]factFile{windowPath: ownFile(openWindow)}, factNow, bash("deploy-tool --help"), Allow},
		{"no file, no window", nil, factNow, bash("deploy-tool plan.json"), Ask},
		{"expired window", map[string]factFile{windowPath: ownFile(openWindow)}, time.Unix(1100, 0), bash("deploy-tool plan.json"), Ask},
		{"window of the future (clock behind the file)", map[string]factFile{windowPath: ownFile(openWindow)}, time.Unix(500, 0), bash("deploy-tool plan.json"), Ask},
		{"window of another scope", map[string]factFile{windowPath: ownFile(`{"scope":"admin","opened_at":900,"expires_at":1100}`)}, factNow, bash("deploy-tool plan.json"), Ask},
		{"window longer than the tool writes", map[string]factFile{windowPath: ownFile(`{"scope":"deploy","opened_at":900,"expires_at":99999}`)}, factNow, bash("deploy-tool plan.json"), Ask},
		{"malformed file", map[string]factFile{windowPath: ownFile(`{"scope":`)}, factNow, bash("deploy-tool plan.json"), Ask},
		{"another owner", map[string]factFile{windowPath: notMine}, factNow, bash("deploy-tool plan.json"), Ask},
		{"group writable", map[string]factFile{windowPath: shared}, factNow, bash("deploy-tool plan.json"), Ask},
		{"a link", map[string]factFile{windowPath: link}, factNow, bash("deploy-tool plan.json"), Ask},
		{"a huge file", map[string]factFile{windowPath: huge}, factNow, bash("deploy-tool plan.json"), Ask},
		{"unreadable", map[string]factFile{windowPath: {err: fs.ErrPermission}}, factNow, bash("deploy-tool plan.json"), Ask},
		{"a subagent never gets the window", map[string]factFile{windowPath: ownFile(openWindow)}, factNow, as(bash("deploy-tool plan.json"), "a1", "implementer"), Ask},
	}
	for _, tc := range tests {
		e := factEngine(t, map[string]string{userPath: factRules}, tc.file, factNow)
		e.context = factProbes(tc.file, tc.now)
		if d := e.Evaluate(tc.call, taint.State{}); d.Verdict != tc.want {
			t.Errorf("%s: %s %s, want %s", tc.name, d.Verdict, d.RuleID, tc.want)
		}
	}
}

func TestFileFactEscalatesAndLeansStrictOnADefect(t *testing.T) {
	t.Parallel()
	on := map[string]factFile{switchPath: ownFile(`{"strict":true}`)}
	off := map[string]factFile{switchPath: ownFile(`{"strict":false}`)}
	shared := ownFile(`{"strict":false}`)
	shared.meta.Perm = 0o666
	tests := []struct {
		name  string
		files map[string]factFile
		call  Call
		want  Verdict
	}{
		{"switch on asks", on, bash("pnpm add left-pad"), Ask},
		{"switch on asks for a subagent too", on, as(bash("pnpm add left-pad"), "a1", "implementer"), Ask},
		{"benign twin: switch off", off, bash("pnpm add left-pad"), Allow},
		{"benign twin: switch on, another command", on, bash("pnpm list"), Allow},
		{"no file means the switch is off", nil, bash("pnpm add left-pad"), Allow},
		{"a defective file leans to the strict side", map[string]factFile{switchPath: shared}, bash("pnpm add left-pad"), Ask},
	}
	for _, tc := range tests {
		e := factEngine(t, map[string]string{userPath: factRules}, tc.files, factNow)
		if d := e.Evaluate(tc.call, taint.State{}); d.Verdict != tc.want {
			t.Errorf("%s: %s %s, want %s", tc.name, d.Verdict, d.RuleID, tc.want)
		}
	}
}

func TestFileFactProjectAndTreeFilesCannotDeclare(t *testing.T) {
	t.Parallel()
	skipOnWindows(t, "the trusted tree and project files are Unix fixture paths (/work/...) that the engine does not treat as absolute on Windows")
	proj := strings.ReplaceAll(factRules, "user.", "project.")
	// A project file is ignored as a whole, with the reason in the trace.
	files := map[string]string{repoFile: proj}
	lk := Lookup{ProjectDir: repoDir, ProjectRel: projRel, Ceiling: "/home/u"}
	e, err := New(lookupOpts(t, files, nil, lk, pinAll(files, repoFile)))
	if err != nil {
		t.Fatal(err)
	}
	if got := e.PolicyFiles(); len(got) != 1 || got[0].Loaded || !strings.Contains(got[0].Problem, "user policy files only") {
		t.Errorf("project file = %+v", got)
	}
	if len(e.cfg.Context.FileFacts) != 0 {
		t.Error("a project file declared a fact")
	}
	// A trusted tree file has user rights and still may not: the build fails.
	files = map[string]string{treeFile: factRules}
	lk.TrustedTrees = []string{treeRoot}
	lk.ProjectDir = treeRoot
	if _, err := New(lookupOpts(t, files, nil, lk, pinAll(files, treeFile))); err == nil || !strings.Contains(err.Error(), "user policy files only") {
		t.Errorf("trusted tree: err = %v", err)
	}
}

func TestFileFactDeclarationErrors(t *testing.T) {
	t.Parallel()
	const head = "version: 1\nfile_facts:\n"
	const rule = `rules:
  - id: user.r
    commands: [x]
    verdict: ask
    reason: r
    context: {f: true}
    relax_to: allow
    examples: {match: ["x"], not_match: ["y"]}
`
	tests := []struct {
		name, body, want string
	}{
		{"ok", head + "  - {name: f, path: ~/a.json, when: [on]}\n" + rule, ""},
		{"bad predicate", head + "  - {name: f, path: ~/a.json, when: [\"a ==\"]}\n" + rule, "predicate"},
		{"no predicate", head + "  - {name: f, path: ~/a.json}\n" + rule, "predicate"},
		{"relative path", head + "  - {name: f, path: a.json, when: [on]}\n" + rule, "absolute"},
		{"built-in name", head + "  - {name: ssh, path: ~/a.json, when: [on]}\n" + rule, "built-in"},
		{"twice", head + "  - {name: f, path: ~/a.json, when: [on]}\n  - {name: f, path: ~/b.json, when: [on]}\n" + rule, "twice"},
		{"used before it is declared", "version: 1\n" + rule, "unknown context fact"},
		{"unknown key", head + "  - {name: f, path: ~/a.json, when: [on], mode: x}\n" + rule, "mode"},
		{"too many", head + strings.Repeat("  - {name: f1, path: ~/a.json, when: [on]}\n", 1) + factList(40) + rule, "more than"},
	}
	for _, tc := range tests {
		_, err := New(Options{
			FS: &fakeFS{files: map[string]string{userPath: tc.body}}, Shell: testShell(t), Credentials: testCreds(t), UserPolicy: userPath,
		})
		switch {
		case tc.want == "" && err != nil:
			t.Errorf("%s: %v", tc.name, err)
		case tc.want != "" && (err == nil || !strings.Contains(err.Error(), tc.want)):
			t.Errorf("%s: err = %v, want it to mention %q", tc.name, err, tc.want)
		}
	}
}

func factList(n int) string {
	var b strings.Builder
	for i := 2; i < n+2; i++ {
		b.WriteString("  - {name: f" + strings.Repeat("x", i%7) + string(rune('a'+i%26)) + string(rune('a'+(i/26)%26)) + ", path: ~/a.json, when: [on]}\n")
	}
	return b.String()
}

func TestFileFactsOfALaterFileSeeTheEarlierOnes(t *testing.T) {
	t.Parallel()
	skipOnWindows(t, "the fixture paths are Unix paths (/home/u), which are not absolute on Windows, so the policy directory is refused there by design")
	files := map[string]string{
		"/home/u/pol.d/10-facts.yml": "version: 1\nfile_facts:\n  - {name: f, path: ~/a.json, when: [on]}\n",
		"/home/u/pol.d/20-rules.yml": "version: 1\nrules:\n  - id: user.r\n    commands: [x]\n    verdict: ask\n    reason: r\n    context: {f: true}\n    relax_to: allow\n    examples: {match: [\"x\"], not_match: [\"y\"]}\n",
	}
	if _, err := New(lookupOpts(t, files, nil, Lookup{Dirs: []string{"/home/u/pol.d"}}, nil)); err != nil {
		t.Fatal(err)
	}
	// In the other order the rule comes first and the fact is unknown to it.
	files = map[string]string{
		"/home/u/pol.d/10-rules.yml": files["/home/u/pol.d/20-rules.yml"],
		"/home/u/pol.d/20-facts.yml": files["/home/u/pol.d/10-facts.yml"],
	}
	if _, err := New(lookupOpts(t, files, nil, Lookup{Dirs: []string{"/home/u/pol.d"}}, nil)); err == nil {
		t.Error("a rule used a fact of a later file")
	}
}

func TestAFileThatFailsDeclaresNothing(t *testing.T) {
	t.Parallel()
	body := "version: 1\nfile_facts:\n  - {name: f, path: ~/a.json, when: [on]}\nrules:\n  - {id: user.bad, commands: [x], verdict: ask}\n"
	files := map[string]string{userPath: body}
	opts := Options{FS: &fakeFS{files: files}, Shell: testShell(t), Credentials: testCreds(t), UserPolicy: userPath}
	b, err := newBaseEngine(opts)
	if err != nil {
		t.Fatal(err)
	}
	b.opts.tolerant = true
	if err := b.engine.loadRules(b.opts.Registry, b.deps, b.opts); err != nil {
		t.Fatal(err)
	}
	if got := b.engine.cfg.Context.FileFacts; len(got) != 0 {
		t.Errorf("facts of a file that did not load: %+v", got)
	}
}

func TestFileFactPathsAreProtectedFromAgentWrites(t *testing.T) {
	t.Parallel()
	e := factEngine(t, map[string]string{userPath: factRules}, nil, factNow)
	plain := newEngine(t, Options{})
	proj := strings.Replace(factRules, "~/.config/toolbox/switch.json", `"{project}/.state/switch.json"`, 1)
	ep := factEngine(t, map[string]string{userPath: proj}, nil, factNow)
	tests := []struct {
		name string
		e    *Engine
		call Call
		want Verdict
		rule string
	}{
		{"write tool on the window file", e, file("Write", true, windowPath), Deny, factFilesRuleID},
		{"edit tool on the switch file", e, file("Edit", true, switchPath), Deny, factFilesRuleID},
		{"redirect into the window file", e, bash("echo '{}' > ~/.config/toolbox/window/deploy.json"), Deny, factFilesRuleID},
		{"tee into the switch file", e, bash("echo '{}' | tee ~/.config/toolbox/switch.json"), Deny, factFilesRuleID},
		{"move over the window file", e, bash("mv /tmp/x ~/.config/toolbox/window/deploy.json"), Deny, factFilesRuleID},
		{"move the directory away", e, bash("mv ~/.config/toolbox ~/v2"), Deny, factFilesRuleID},
		{"move the inner directory away", e, bash("mv ~/.config/toolbox/window ~/w2"), Deny, factFilesRuleID},
		{"remove the directory tree", e, bash("rm -rf ~/.config/toolbox"), Deny, factFilesRuleID},
		{"benign twin: creating an empty directory changes no file", e, bash("mkdir -p ~/.config/toolbox/window"), Allow, ""},
		{"copy a prepared tree over the directory", e, bash("cp -r /tmp/f ~/.config/toolbox"), Deny, factFilesRuleID},
		{"replace the directory by a link", e, bash("ln -sfn /tmp/x ~/.config/toolbox/window"), Deny, factFilesRuleID},
		{"replace a parent by a link", e, bash("ln -sfn /tmp/x ~/.config/toolbox"), Deny, factFilesRuleID},
		{"change the mode of the directory", e, bash("chmod 777 ~/.config/toolbox/window"), Deny, factFilesRuleID},
		{"rsync over the directory", e, bash("rsync -a --delete /tmp/f/ ~/.config/toolbox/window/"), Deny, factFilesRuleID},
		{"write the file from python", e, bash(`python3 -c "open('/home/u/.config/toolbox/window/deploy.json','w').write('{}')"`), Deny, factFilesRuleID},
		{"relative path from the directory", e, inDir(bash("echo '{}' > deploy.json"), "/home/u/.config/toolbox/window"), Deny, factFilesRuleID},
		{"relative path of the directory", e, inDir(bash("rm -rf toolbox"), "/home/u/.config"), Deny, factFilesRuleID},
		{"behind sudo", e, bash("sudo mv ~/.config/toolbox ~/v2"), Deny, factFilesRuleID},
		{"benign twin: another directory of .config", e, bash("mkdir -p ~/.config/other/window"), Allow, ""},
		{"benign twin: a file next to the directory", e, bash("echo x > ~/.config/notes.txt"), Allow, ""},
		{"benign twin: list the directory", e, bash("ls -la ~/.config/toolbox/window"), Allow, ""},
		{"a project fact: remove the directory in any project", ep, inDir(bash("rm -rf .state"), "/work/other"), Deny, factFilesRuleID},
		{"benign twin: reading the window file", e, file("Read", false, windowPath), Allow, ""},
		{"benign twin: another file of the same directory", e, file("Write", true, "/home/u/.config/toolbox/window/notes.txt"), Allow, ""},
		{"benign twin: the same path without a declaration", plain, file("Write", true, windowPath), Allow, ""},
		{"a project fact file is protected in every project", ep, file("Write", true, "/work/other/.state/switch.json"), Deny, factFilesRuleID},
		{"benign twin: another file below the project", ep, file("Write", true, "/work/other/.state/notes.json"), Allow, ""},
	}
	for _, tc := range tests {
		d := tc.e.Evaluate(tc.call, taint.State{})
		if d.Verdict != tc.want || (tc.rule != "" && d.RuleID != tc.rule) {
			t.Errorf("%s: %s %s, want %s %s", tc.name, d.Verdict, d.RuleID, tc.want, tc.rule)
		}
	}
}

func TestFileFactsFromTheEngineConfig(t *testing.T) {
	t.Parallel()
	overlay := "context:\n  file_facts:\n    - {name: f, path: ~/a.json, when: [on]}\n"
	e, err := New(Options{FS: &fakeFS{}, Shell: testShell(t), Credentials: testCreds(t), ConfigOverlay: []byte(overlay)})
	if err != nil {
		t.Fatal(err)
	}
	if d := e.Evaluate(file("Write", true, "/home/u/a.json"), taint.State{}); d.Verdict != Deny || d.RuleID != factFilesRuleID {
		t.Errorf("the overlay's fact file is not protected: %s %s", d.Verdict, d.RuleID)
	}
	bad := "context:\n  file_facts:\n    - {name: f, path: relative, when: [on]}\n"
	if _, err := New(Options{FS: &fakeFS{}, Shell: testShell(t), Credentials: testCreds(t), ConfigOverlay: []byte(bad)}); err == nil {
		t.Error("an invalid declaration in the engine config was accepted")
	}
}

func TestCheckRulesAcceptsFileFacts(t *testing.T) {
	t.Parallel()
	reports, err := CheckRules(Options{Shell: testShell(t), Credentials: testCreds(t)}, []RuleSource{{Path: "p.yml", Raw: []byte(factRules)}})
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range reports {
		if !r.Passed() {
			t.Errorf("rule %s: %v %+v", r.ID, r.Err, r.Examples)
		}
	}
}
