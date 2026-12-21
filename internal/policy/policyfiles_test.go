package policy

import (
	"path"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lukassto/zaslon/internal/slashpath"
	"github.com/lukassto/zaslon/internal/taint"
)

// askFile is a policy file with one rule that asks for `<cmd> run`.
func askFile(id, cmd string) string {
	return "version: 1\nrules:\n  - id: " + id + "\n    commands: [" + cmd + "]\n    words: [run]\n    verdict: ask\n    reason: \"" + cmd + " asks.\"\n" +
		"    examples:\n      match: [\"" + cmd + " run\"]\n      not_match: [\"" + cmd + " list\"]\n"
}

// allowFile is a policy file with one exact allow of `terraform destroy`.
func allowFile(id string) string {
	return "version: 1\nrules:\n  - id: " + id + "\n    verdict: allow\n    exact: [terraform, destroy]\n    reason: Sandbox stack.\n" +
		"    examples:\n      match: [\"terraform destroy\"]\n      not_match: [\"terraform plan\"]\n"
}

const (
	projRel   = ".zaslon/policy.yaml"
	treeRoot  = "/home/u/ws/acme"
	repoDir   = "/home/u/ws/acme/repo"
	repoFile  = repoDir + "/" + projRel
	treeFile  = treeRoot + "/" + projRel
	wsFile    = "/home/u/ws/" + projRel
	homeFile  = "/home/u/" + projRel
	aboveFile = "/home/" + projRel
)

func lookupOpts(t *testing.T, files, links map[string]string, lk Lookup, pins pathPins) Options {
	t.Helper()
	return Options{
		FS: &fakeFS{files: files, links: links}, Shell: testShell(t), Credentials: testCreds(t),
		Lookup: lk, Trust: pins,
	}
}

func pinAll(files map[string]string, paths ...string) pathPins {
	pins := pathPins{}
	for _, p := range paths {
		pins[p] = sha256Hex(files[p])
	}
	return pins
}

func lookupVerdict(e *Engine, cmd string) (Verdict, string) {
	d := e.Evaluate(bash(cmd), taint.State{})
	return d.Verdict, d.RuleID
}

func TestUserPolicyDirsLoadInNameOrder(t *testing.T) {
	t.Parallel()
	skipOnWindows(t, "the fixture paths are Unix paths (/home/u), which are not absolute on Windows, so the policy directory is refused there by design")
	files := map[string]string{
		"/home/u/pol.d/20-b.yml":     askFile("user.b", "bbb"),
		"/home/u/pol.d/10-a.yml":     askFile("user.a", "aaa"),
		"/home/u/pol.d/notes.txt":    "not a policy",
		"/home/u/pol.d/.30-c.yml":    "broken: [",
		"/home/u/pol.d/40-d.yaml":    "broken: [",
		"/home/u/other.d/05-e.yml":   askFile("user.e", "eee"),
		"/home/u/pol.d/sub/deep.yml": "broken: [",
	}
	opts := lookupOpts(t, files, nil, Lookup{Dirs: []string{"/home/u/pol.d", "/home/u/other.d"}}, nil)
	e, err := New(opts)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, f := range e.PolicyFiles() {
		got = append(got, f.Path)
		if f.Authority != AuthorityUser || f.NeedsPin || !f.Loaded || f.Rules != 1 {
			t.Errorf("file %+v", f)
		}
	}
	want := "/home/u/pol.d/10-a.yml /home/u/pol.d/20-b.yml /home/u/other.d/05-e.yml"
	if strings.Join(got, " ") != want {
		t.Errorf("load order = %v, want %s", got, want)
	}
	tests := []struct {
		cmd  string
		want Verdict
		rule string
	}{
		{"aaa run", Ask, "user.a"},
		{"bbb run", Ask, "user.b"},
		{"eee run", Ask, "user.e"},
		{"aaa list", Allow, ""},
		{"ccc run", Allow, ""},
	}
	for _, tc := range tests {
		if v, r := lookupVerdict(e, tc.cmd); v != tc.want || (tc.rule != "" && r != tc.rule) {
			t.Errorf("%q = %s %s, want %s %s", tc.cmd, v, r, tc.want, tc.rule)
		}
	}
}

func TestBrokenDirFileFailsClosedAndDoctorSeesEveryFile(t *testing.T) {
	t.Parallel()
	skipOnWindows(t, "the fixture paths are Unix paths (/home/u), which are not absolute on Windows, so the policy directory is refused there by design")
	files := map[string]string{
		"/home/u/pol.d/10-a.yml": askFile("user.a", "aaa"),
		"/home/u/pol.d/20-b.yml": strings.Replace(askFile("user.b", "bbb"), `["bbb list"]`, `["bbb run"]`, 1),
		"/home/u/pol.d/30-c.yml": askFile("user.c", "ccc"),
	}
	opts := lookupOpts(t, files, nil, Lookup{Dirs: []string{"/home/u/pol.d"}}, nil)
	if _, err := New(opts); err == nil || !strings.Contains(err.Error(), "/home/u/pol.d/20-b.yml") || !strings.Contains(err.Error(), "user.b") {
		t.Fatalf("a broken file must stop the build and name itself: %v", err)
	}
	got, err := InspectPolicyFiles(opts)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 || !got[0].Loaded || got[1].Loaded || !strings.Contains(got[1].Problem, "user.b") || !got[2].Loaded {
		t.Errorf("inspect = %+v", got)
	}
}

func TestUserPolicyDirProblems(t *testing.T) {
	t.Parallel()
	skipOnWindows(t, "the fixture paths are Unix paths (/home/u), which are not absolute on Windows, so the policy directory is refused there by design")
	tests := []struct {
		name  string
		files map[string]string
		dirs  []string
		want  string
	}{
		{"missing directory", map[string]string{"/x/y": ""}, []string{"/home/u/nowhere.d"}, "nowhere.d"},
		{"relative directory", nil, []string{"pol.d"}, "absolute"},
		{"unparseable file", map[string]string{"/home/u/pol.d/a.yml": "rules: ["}, []string{"/home/u/pol.d"}, "a.yml"},
		{"same id twice", map[string]string{
			"/home/u/pol.d/a.yml": askFile("user.a", "aaa"), "/home/u/pol.d/b.yml": askFile("user.a", "bbb"),
		}, []string{"/home/u/pol.d"}, "duplicate"},
	}
	for _, tc := range tests {
		_, err := New(lookupOpts(t, tc.files, nil, Lookup{Dirs: tc.dirs}, nil))
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: err = %v, want it to mention %q", tc.name, err, tc.want)
		}
	}
}

func TestPolicyFileLimit(t *testing.T) {
	t.Parallel()
	skipOnWindows(t, "the fixture paths are Unix paths (/home/u), which are not absolute on Windows, so the policy directory is refused there by design")
	files := map[string]string{}
	for i := range 65 {
		files["/home/u/pol.d/"+strings.Repeat("a", i+1)+".yml"] = "version: 1\nrules: []\n"
	}
	if _, err := New(lookupOpts(t, files, nil, Lookup{Dirs: []string{"/home/u/pol.d"}}, nil)); err == nil || !strings.Contains(err.Error(), "more than 64") {
		t.Errorf("err = %v", err)
	}
}

func TestDirFilesHaveUserRightsProjectFilesDoNot(t *testing.T) {
	t.Parallel()
	skipOnWindows(t, "the fixture paths are Unix paths (/home/u), which are not absolute on Windows, so the policy directory is refused there by design")
	files := map[string]string{
		"/home/u/pol.d/a.yml": allowFile("user.allow-destroy"),
		repoFile:              allowFile("project.allow-destroy"),
	}
	lk := Lookup{Dirs: []string{"/home/u/pol.d"}, ProjectDir: repoDir, ProjectRel: projRel}
	e, err := New(lookupOpts(t, files, nil, lk, pinAll(files, repoFile)))
	if err != nil {
		t.Fatal(err)
	}
	if v, r := lookupVerdict(e, "terraform destroy"); v != Allow || r != "user.allow-destroy" {
		t.Errorf("the allow of a user directory file = %s %s", v, r)
	}
	// The project file alone: its allow is dropped with a note.
	files2 := map[string]string{repoFile: files[repoFile]}
	e2, err := New(lookupOpts(t, files2, nil, Lookup{ProjectDir: repoDir, ProjectRel: projRel}, pinAll(files2, repoFile)))
	if err != nil {
		t.Fatal(err)
	}
	if v, _ := lookupVerdict(e2, "terraform destroy"); v != Ask {
		t.Errorf("a project allow lowered a verdict: %s", v)
	}
}

func TestAncestorProjectPolicies(t *testing.T) {
	t.Parallel()
	skipOnWindows(t, "policy ancestor lookup returns no directories for Windows paths by design (policyfiles.go ancestors), and the fixture paths are Unix paths")
	files := map[string]string{
		repoFile:  askFile("project.near", "near"),
		treeFile:  askFile("project.mid", "mid"),
		wsFile:    askFile("project.ws", "wsc"),
		homeFile:  askFile("project.home", "homec"),
		aboveFile: askFile("project.above", "abovec"),
	}
	lk := Lookup{ProjectDir: repoDir, ProjectRel: projRel, Ceiling: "/home/u"}
	e, err := New(lookupOpts(t, files, nil, lk, pinAll(files, repoFile, treeFile, wsFile, homeFile, aboveFile)))
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, f := range e.PolicyFiles() {
		got = append(got, f.Path)
		if f.Authority != AuthorityProject || !f.NeedsPin || !f.Pinned || !f.Loaded {
			t.Errorf("file %+v", f)
		}
	}
	if want := strings.Join([]string{repoFile, treeFile, wsFile, homeFile}, " "); strings.Join(got, " ") != want {
		t.Errorf("files = %v, want nearest first up to the ceiling: %s", got, want)
	}
	for cmd, want := range map[string]Verdict{"near run": Ask, "mid run": Ask, "wsc run": Ask, "homec run": Ask, "abovec run": Allow, "near list": Allow} {
		if v, _ := lookupVerdict(e, cmd); v != want {
			t.Errorf("%q = %s, want %s", cmd, v, want)
		}
	}
}

func TestAncestorLookupNeedsItsOwnPinPerFile(t *testing.T) {
	t.Parallel()
	skipOnWindows(t, "policy ancestor lookup returns no directories for Windows paths by design (policyfiles.go ancestors), and the fixture paths are Unix paths")
	same := askFile("project.same", "same")
	files := map[string]string{repoFile: same, treeFile: strings.Replace(same, "project.same", "project.other", 1)}
	lk := Lookup{ProjectDir: repoDir, ProjectRel: projRel, Ceiling: "/home/u"}
	// Only the ancestor is pinned: the nearest file stays out and says why.
	e, err := New(lookupOpts(t, files, nil, lk, pinAll(files, treeFile)))
	if err != nil {
		t.Fatal(err)
	}
	pinned := map[string]bool{}
	for _, f := range e.PolicyFiles() {
		pinned[f.Path] = f.Pinned && f.Loaded
	}
	if pinned[repoFile] || !pinned[treeFile] {
		t.Errorf("pins = %v", pinned)
	}
	if n := strings.Join(e.Notes(), "\n"); !strings.Contains(n, repoFile) || !strings.Contains(n, "not pinned") {
		t.Errorf("notes = %q", n)
	}
	// The same content pinned at the wrong path counts for the ancestor never.
	// The nearest file keeps the hash-only pins of earlier versions.
	e2, err := New(lookupOpts(t, files, nil, lk, pathPins{"/elsewhere/" + projRel: sha256Hex(same)}))
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]bool{}
	for _, f := range e2.PolicyFiles() {
		got[f.Path] = f.Loaded
	}
	if !got[repoFile] || got[treeFile] || len(e2.Notes()) != 1 {
		t.Errorf("loaded = %v, notes = %v", got, e2.Notes())
	}
}

func TestAncestorCeiling(t *testing.T) {
	t.Parallel()
	skipOnWindows(t, "policy ancestor lookup returns no directories for Windows paths by design (policyfiles.go ancestors), and the fixture paths are Unix paths")
	files := map[string]string{homeFile: askFile("project.home", "homec"), wsFile: askFile("project.ws", "wsc")}
	pins := pinAll(files, homeFile, wsFile)
	tests := []struct {
		name string
		lk   Lookup
		want []string
	}{
		{"ceiling inclusive", Lookup{ProjectDir: repoDir, Ceiling: "/home/u"}, []string{wsFile, homeFile}},
		{"lower ceiling", Lookup{ProjectDir: repoDir, Ceiling: "/home/u/ws"}, []string{wsFile}},
		{"ceiling is the project dir", Lookup{ProjectDir: "/home/u/ws", Ceiling: "/home/u/ws"}, []string{wsFile}},
		{"no ceiling means no ancestors", Lookup{ProjectDir: repoDir}, nil},
		{"project outside the ceiling", Lookup{ProjectDir: "/tmp/proj", Ceiling: "/home/u"}, nil},
		{"a ceiling that is a sibling prefix", Lookup{ProjectDir: "/home/u2/proj", Ceiling: "/home/u"}, nil},
	}
	for _, tc := range tests {
		tc.lk.ProjectRel = projRel
		e, err := New(lookupOpts(t, files, nil, tc.lk, pins))
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		var got []string
		for _, f := range e.PolicyFiles() {
			got = append(got, f.Path)
		}
		if strings.Join(got, " ") != strings.Join(tc.want, " ") {
			t.Errorf("%s: files = %v, want %v", tc.name, got, tc.want)
		}
	}
}

// TestAncestorLookupNeverFollowsLinksOut covers the two ways a link could move
// the lookup: a project directory that is a link, and a policy file that is one.
func TestAncestorLookupNeverFollowsLinksOut(t *testing.T) {
	t.Parallel()
	skipOnWindows(t, "policy ancestor lookup returns no directories for Windows paths by design (policyfiles.go ancestors), and the fixture paths are Unix paths")
	evil := "/tmp/evil/policy.yaml"
	files := map[string]string{wsFile: askFile("project.evil", "evilc"), evil: askFile("project.evil", "evilc")}
	links := map[string]string{wsFile: evil}
	lk := Lookup{ProjectDir: repoDir, ProjectRel: projRel, Ceiling: "/home/u"}
	e, err := New(lookupOpts(t, files, links, lk, pathPins{wsFile: sha256Hex(files[wsFile]), evil: sha256Hex(files[evil])}))
	if err != nil {
		t.Fatal(err)
	}
	if v, _ := lookupVerdict(e, "evilc run"); v != Allow {
		t.Error("a policy file that links out of its directory was applied")
	}
	got := e.PolicyFiles()
	if len(got) != 1 || got[0].Loaded || !strings.Contains(got[0].Problem, "leads out") {
		t.Errorf("files = %+v", got)
	}

	// A project directory below a link: the climb follows the real directories,
	// so the ceiling holds for the real place and a link cannot add directories.
	files2 := map[string]string{wsFile: askFile("project.ws", "wsc"), "/srv/" + projRel: askFile("project.srv", "srvc")}
	links2 := map[string]string{"/home/u/ws/link": "/srv/data/app"}
	lk2 := Lookup{ProjectDir: "/home/u/ws/link", ProjectRel: projRel, Ceiling: "/home/u"}
	e2, err := New(lookupOpts(t, files2, links2, lk2, pinAll(files2, wsFile, "/srv/"+projRel)))
	if err != nil {
		t.Fatal(err)
	}
	if got := e2.PolicyFiles(); len(got) != 0 {
		t.Errorf("a project that really lies outside the ceiling got ancestors: %+v", got)
	}
}

func TestTrustedTreeFileHasUserRightsAndNeedsItsPin(t *testing.T) {
	t.Parallel()
	skipOnWindows(t, "the trusted tree and project files are Unix fixture paths (/work/...) that the engine does not treat as absolute on Windows")
	files := map[string]string{treeFile: allowFile("user.tree-allow"), repoFile: allowFile("project.repo-allow")}
	lk := Lookup{ProjectDir: repoDir, ProjectRel: projRel, Ceiling: "/home/u", TrustedTrees: []string{treeRoot}}
	e, err := New(lookupOpts(t, files, nil, lk, pinAll(files, treeFile, repoFile)))
	if err != nil {
		t.Fatal(err)
	}
	byPath := map[string]FileInfo{}
	for _, f := range e.PolicyFiles() {
		byPath[f.Path] = f
	}
	if byPath[treeFile].Authority != AuthorityTree || byPath[repoFile].Authority != AuthorityProject {
		t.Errorf("authorities: %+v", byPath)
	}
	// The tree file is the user's: its allow works, and a project file below the
	// tree is still a project file.
	if v, r := lookupVerdict(e, "terraform destroy"); v != Allow || r != "user.tree-allow" {
		t.Errorf("the allow of a trusted tree file = %s %s", v, r)
	}

	// Without its pin the file does not count, and because it has user rights the
	// build fails: the hook asks for every call instead of dropping the rules.
	_, err = New(lookupOpts(t, files, nil, lk, pinAll(files, repoFile)))
	if err == nil || !strings.Contains(err.Error(), treeFile) || !strings.Contains(err.Error(), "pinned") {
		t.Errorf("an unpinned trusted tree file: %v", err)
	}
	// A broken file in the tree fails closed too.
	files[treeFile] = strings.Replace(allowFile("user.tree-allow"), `["terraform plan"]`, `["terraform destroy"]`, 1)
	if _, err = New(lookupOpts(t, files, nil, lk, pinAll(files, treeFile, repoFile))); err == nil {
		t.Error("a broken trusted tree file was ignored")
	}
}

func TestTrustedTreeMatchesTheRealDirectory(t *testing.T) {
	t.Parallel()
	skipOnWindows(t, "the trusted tree and project files are Unix fixture paths (/work/...) that the engine does not treat as absolute on Windows")
	// The config names the tree through a link, the climb meets it by its real name.
	files := map[string]string{treeFile: askFile("user.tree", "treec")}
	links := map[string]string{"/mnt/acme": treeRoot}
	lk := Lookup{ProjectDir: repoDir, ProjectRel: projRel, Ceiling: "/home/u", TrustedTrees: []string{"/mnt/acme"}}
	e, err := New(lookupOpts(t, files, links, lk, pinAll(files, treeFile)))
	if err != nil {
		t.Fatal(err)
	}
	if got := e.PolicyFiles(); len(got) != 1 || got[0].Authority != AuthorityTree {
		t.Errorf("files = %+v", got)
	}
	// A tree entry that only shares a prefix with the directory marks nothing.
	lk.TrustedTrees = []string{"/home/u/ws/limus"}
	e, err = New(lookupOpts(t, files, nil, lk, pinAll(files, treeFile)))
	if err != nil {
		t.Fatal(err)
	}
	if got := e.PolicyFiles(); len(got) != 1 || got[0].Authority != AuthorityProject {
		t.Errorf("files = %+v", got)
	}
}

func TestLookupWithoutProjectDirKeepsTheSingleProjectFile(t *testing.T) {
	t.Parallel()
	files := map[string]string{projectPath: projectRules}
	e, err := New(Options{
		FS: &fakeFS{files: files}, Shell: testShell(t), Credentials: testCreds(t), ProjectPolicy: projectPath,
		Trust: pathPins{projectPath: sha256Hex(projectRules)}, Lookup: Lookup{Ceiling: "/home/u"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if v, _ := lookupVerdict(e, "make deploy"); v != Ask {
		t.Errorf("verdict %s", v)
	}
}

// everythingFS reports that every path exists and resolves to itself, so the
// lookup under test meets a file in each directory.
type everythingFS struct{ fakeFS }

func (*everythingFS) EvalSymlinks(p string) (string, error) { return path.Clean(p), nil }

// FuzzPolicyLookup throws arbitrary directories at the lookup. It must not
// panic, and it must never list a project file above the ceiling, whatever the
// relative path of the file looks like.
func FuzzPolicyLookup(f *testing.F) {
	f.Add("/home/u/ws/acme/repo", "/home/u", "/home/u/ws/acme", ".zaslon/policy.yaml")
	f.Add("/", "/", "/", "p.yml")
	f.Add("/a/../b", "/a", "", "../x")
	f.Add("/home/u/ws", "/home/u/ws/..", "x", "")
	f.Fuzz(func(t *testing.T, project, ceiling, tree, rel string) {
		e := &Engine{fs: &everythingFS{}, cfg: &Config{}}
		e.cfg.Limits.MaxPolicyFiles = 64
		lk := Lookup{ProjectDir: project, ProjectRel: rel, Ceiling: ceiling, TrustedTrees: []string{tree}}
		srcs := e.sources(Options{Lookup: lk})
		root := path.Clean(ceiling)
		for i, s := range srcs {
			if i == 0 || s.problem != "" || !path.IsAbs(root) || !path.IsAbs(project) {
				continue
			}
			if !slashpath.Inside(filepath.ToSlash(s.path), root) {
				t.Fatalf("file %q is above the ceiling %q (project %q, rel %q)", s.path, root, project, rel)
			}
		}
	})
}
