package ctxfacts

import (
	"context"
	"errors"
	"io/fs"
	"strings"
	"testing"
)

func testSettings() Settings {
	return Settings{
		TimeoutMS: 30, ProtectedBranches: []string{"main", "release/*"}, DirtyCap: 5, CapMark: "+", MaxPaths: 2,
		SSHVars: []string{"SSH_CONNECTION", "SSH_TTY"}, KubeConfig: ".kube/config", KubeKey: "current-context", KubeFlag: "--context",
		KubeProd: []string{"*prod*"}, CloudVars: []string{"AWS_PROFILE", "GOOGLE_CLOUD_PROJECT"}, CloudProd: []string{"*prod*"},
		MonorepoMarkers: []string{"pnpm-workspace.yaml"},
		Git: GitWords{
			Bin: "git", Dir: ".git", Head: "HEAD", HeadPrefix: "ref: refs/heads/", OriginPrefix: "ref: refs/remotes/",
			OriginHead: "refs/remotes/origin/HEAD", GitDirPrefix: "gitdir: ", CommonDir: "commondir", Status: []string{"status", "--porcelain"},
		},
	}
}

// fakeWorld is an in-memory machine: files, directories, environment and the
// output of git status per directory.
type fakeWorld struct {
	files  map[string]string
	dirs   map[string]bool
	env    map[string]string
	status map[string]string
	runErr error
	runs   []string
	euid   int
}

func (w *fakeWorld) probes() *Probes {
	return &Probes{
		Run: func(_ context.Context, dir, name string, args ...string) ([]byte, error) {
			w.runs = append(w.runs, dir+" "+name+" "+strings.Join(args, " "))
			if w.runErr != nil {
				return nil, w.runErr
			}
			return []byte(w.status[dir]), nil
		},
		Getenv: func(k string) string { return w.env[k] },
		ReadFile: func(p string) ([]byte, error) {
			if s, ok := w.files[p]; ok {
				return []byte(s), nil
			}
			return nil, fs.ErrNotExist
		},
		Exists:  func(p string) bool { _, f := w.files[p]; return f || w.dirs[p] },
		IsDir:   func(p string) bool { return w.dirs[p] },
		Geteuid: func() int { return w.euid },
	}
}

func repoWorld() *fakeWorld {
	return &fakeWorld{
		files: map[string]string{"/r/.git/HEAD": "ref: refs/heads/main\n"},
		dirs:  map[string]bool{"/r": true, "/r/.git": true, "/r/src": true},
		env:   map[string]string{}, status: map[string]string{},
	}
}

func TestBranchProtected(t *testing.T) {
	for _, tc := range []struct {
		name   string
		head   string
		origin string
		want   Value
	}{
		{"listed", "ref: refs/heads/main", "", Value{Known: true, Bool: true, Text: "main"}},
		{"glob", "ref: refs/heads/release/1.2", "", Value{Known: true, Bool: true, Text: "release/1.2"}},
		{"feature", "ref: refs/heads/feature/x", "", Value{Known: true, Text: "feature/x"}},
		{"repo default", "ref: refs/heads/trunk-x", "ref: refs/remotes/origin/trunk-x", Value{Known: true, Bool: true, Text: "trunk-x"}},
		{"detached", "0123456789abcdef", "", Value{Known: true}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := repoWorld()
			w.files["/r/.git/HEAD"] = tc.head + "\n"
			if tc.origin != "" {
				w.files["/r/.git/refs/remotes/origin/HEAD"] = tc.origin
			}
			if got := w.probes().Probe(context.Background(), FactBranchProtected, Request{Dir: "/r/src"}, testSettings()); got != tc.want {
				t.Fatalf("got %+v, want %+v", got, tc.want)
			}
			if len(w.runs) != 0 {
				t.Fatalf("branch probe started a process: %v", w.runs)
			}
		})
	}
}

func TestBranchOutsideRepoAndInWorktree(t *testing.T) {
	w := repoWorld()
	if got := w.probes().Probe(context.Background(), FactBranchProtected, Request{Dir: "/elsewhere"}, testSettings()); got != (Value{Known: true}) {
		t.Fatalf("outside a repo: %+v", got)
	}
	w.files["/wt/.git"] = "gitdir: /r/.git/worktrees/wt\n"
	w.dirs["/wt"] = true
	w.files["/r/.git/worktrees/wt/HEAD"] = "ref: refs/heads/main\n"
	w.files["/r/.git/worktrees/wt/commondir"] = "../..\n"
	w.files["/r/.git/refs/remotes/origin/HEAD"] = "ref: refs/remotes/origin/main\n"
	if got := w.probes().Probe(context.Background(), FactBranchProtected, Request{Dir: "/wt"}, testSettings()); !got.Bool || got.Text != "main" {
		t.Fatalf("worktree: %+v", got)
	}
	w.files["/r/.git/worktrees/wt/HEAD"] = ""
	delete(w.files, "/r/.git/worktrees/wt/HEAD")
	if got := w.probes().Probe(context.Background(), FactBranchProtected, Request{Dir: "/wt"}, testSettings()); got.Known {
		t.Fatalf("unreadable HEAD must be unknown: %+v", got)
	}
}

func TestDirtyFiles(t *testing.T) {
	w := repoWorld()
	w.status["/r/src"] = " M a.go\n?? b.go\n"
	got := w.probes().Probe(context.Background(), FactDirtyFiles, Request{Dir: "/r", Paths: []string{"/r/src"}}, testSettings())
	if got != (Value{Known: true, Num: 2, Text: "2"}) {
		t.Fatalf("got %+v", got)
	}
	if len(w.runs) != 1 || !strings.HasSuffix(w.runs[0], "git status --porcelain -- /r/src") {
		t.Fatalf("runs = %v", w.runs)
	}
}

func TestDirtyFilesCapsAndOutsideRepo(t *testing.T) {
	w := repoWorld()
	w.status["/r"] = strings.Repeat(" M f\n", 9)
	got := w.probes().Probe(context.Background(), FactDirtyFiles, Request{Dir: "/r"}, testSettings())
	if got != (Value{Known: true, Num: 5, Text: "5+"}) {
		t.Fatalf("capped: %+v", got)
	}
	w.runs = nil
	got = w.probes().Probe(context.Background(), FactDirtyFiles, Request{Dir: "/tmp/x", Paths: []string{"/tmp/x/dist"}}, testSettings())
	if got != (Value{Known: true, Text: "0"}) || len(w.runs) != 0 {
		t.Fatalf("outside a repo: %+v, runs %v", got, w.runs)
	}
}

func TestDirtyFilesFailureIsUnknown(t *testing.T) {
	w := repoWorld()
	w.runErr = errors.New("git: timed out")
	if got := w.probes().Probe(context.Background(), FactDirtyFiles, Request{Dir: "/r"}, testSettings()); got.Known {
		t.Fatalf("got %+v", got)
	}
}

func TestDirtyFilesLimitsThePathsCounted(t *testing.T) {
	w := repoWorld()
	w.dirs["/r/a"], w.dirs["/r/b"], w.dirs["/r/c"] = true, true, true
	w.probes().Probe(context.Background(), FactDirtyFiles, Request{Dir: "/r", Paths: []string{"/r/a", "/r/b", "/r/c"}}, testSettings())
	if len(w.runs) != 2 {
		t.Fatalf("runs = %v, want 2 (max_paths)", w.runs)
	}
}

func TestExpiredContextIsUnknown(t *testing.T) {
	w := repoWorld()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	for _, f := range []string{FactDirtyFiles, FactBranchProtected, FactSSH, FactKubeProd} {
		if got := w.probes().Probe(ctx, f, Request{Dir: "/r"}, testSettings()); got.Known {
			t.Errorf("%s: %+v", f, got)
		}
	}
	if len(w.runs) != 0 {
		t.Fatalf("a process started after the budget ended: %v", w.runs)
	}
}

func TestHostFacts(t *testing.T) {
	w := repoWorld()
	p := w.probes()
	s := testSettings()
	if got := p.Probe(context.Background(), FactSSH, Request{}, s); !got.Known || got.Bool {
		t.Fatalf("ssh without vars: %+v", got)
	}
	w.env["SSH_TTY"] = "/dev/pts/1"
	if got := p.Probe(context.Background(), FactSSH, Request{}, s); !got.Bool {
		t.Fatalf("ssh with SSH_TTY: %+v", got)
	}
	w.euid = 1000
	if got := p.Probe(context.Background(), FactRoot, Request{}, s); got.Bool {
		t.Fatalf("root as user: %+v", got)
	}
	w.euid = 0
	if got := p.Probe(context.Background(), FactRoot, Request{}, s); !got.Bool {
		t.Fatalf("root: %+v", got)
	}
}

func TestKubeProd(t *testing.T) {
	w := repoWorld()
	p := w.probes()
	s := testSettings()
	req := Request{Home: "/home/u"}
	if got := p.Probe(context.Background(), FactKubeProd, req, s); got != (Value{Known: true}) {
		t.Fatalf("no kube config: %+v", got)
	}
	w.files["/home/u/.kube/config"] = "apiVersion: v1\nusers:\n- name: x\n  user:\n    token: SECRET\ncurrent-context: \"eu-prod-1\"\n"
	got := p.Probe(context.Background(), FactKubeProd, req, s)
	if got != (Value{Known: true, Bool: true, Text: "eu-prod-1"}) {
		t.Fatalf("prod context: %+v", got)
	}
	if strings.Contains(got.Text, "SECRET") {
		t.Fatal("the answer carries file content")
	}
	req.Args = []string{"get", "--context", "dev-1"}
	if got := p.Probe(context.Background(), FactKubeProd, req, s); got.Bool || got.Text != "dev-1" {
		t.Fatalf("--context override: %+v", got)
	}
	req.Args = []string{"--context=prod-x"}
	if got := p.Probe(context.Background(), FactKubeProd, req, s); !got.Bool {
		t.Fatalf("--context=: %+v", got)
	}
}

func TestKubeUnreadableConfigIsUnknown(t *testing.T) {
	w := repoWorld()
	w.dirs["/home/u/.kube/config"] = true // exists but cannot be read as a file
	if got := w.probes().Probe(context.Background(), FactKubeProd, Request{Home: "/home/u"}, testSettings()); got.Known {
		t.Fatalf("got %+v", got)
	}
}

func TestCloudProd(t *testing.T) {
	w := repoWorld()
	p := w.probes()
	s := testSettings()
	if got := p.Probe(context.Background(), FactCloudProd, Request{}, s); got != (Value{Known: true}) {
		t.Fatalf("empty: %+v", got)
	}
	w.env["AWS_PROFILE"] = "dev"
	w.env["GOOGLE_CLOUD_PROJECT"] = "acme-PROD"
	if got := p.Probe(context.Background(), FactCloudProd, Request{}, s); !got.Bool || got.Text != "GOOGLE_CLOUD_PROJECT=acme-PROD" {
		t.Fatalf("env: %+v", got)
	}
	w.env["GOOGLE_CLOUD_PROJECT"] = ""
	req := Request{Assigns: []string{"AWS_PROFILE=prod-eu"}}
	if got := p.Probe(context.Background(), FactCloudProd, req, s); !got.Bool || got.Text != "AWS_PROFILE=prod-eu" {
		t.Fatalf("assignment: %+v", got)
	}
}

func TestMonorepo(t *testing.T) {
	w := repoWorld()
	w.files["/r/pnpm-workspace.yaml"] = ""
	p := w.probes()
	if got := p.Probe(context.Background(), FactMonorepo, Request{Dir: "/r/src"}, testSettings()); !got.Bool || got.Text != "/r" {
		t.Fatalf("inside: %+v", got)
	}
	if got := p.Probe(context.Background(), FactMonorepo, Request{Dir: "/other"}, testSettings()); got != (Value{Known: true}) {
		t.Fatalf("outside: %+v", got)
	}
}

func TestUnknownFactName(t *testing.T) {
	if got := repoWorld().probes().Probe(context.Background(), "moon", Request{}, testSettings()); got.Known {
		t.Fatalf("got %+v", got)
	}
}

func TestParseCondAndEval(t *testing.T) {
	for _, tc := range []struct {
		fact, raw string
		v         Value
		want      State
	}{
		{FactSSH, "true", Value{Known: true, Bool: true}, Yes},
		{FactSSH, "true", Value{Known: true}, No},
		{FactSSH, "false", Value{Known: true}, Yes},
		{FactSSH, "true", Value{}, Maybe},
		{FactDirtyFiles, ">0", Value{Known: true, Num: 1}, Yes},
		{FactDirtyFiles, ">0", Value{Known: true}, No},
		{FactDirtyFiles, "0", Value{Known: true}, Yes},
		{FactDirtyFiles, "= 2", Value{Known: true, Num: 2}, Yes},
		{FactDirtyFiles, ">=3", Value{Known: true, Num: 2}, No},
		{FactDirtyFiles, "<3", Value{Known: true, Num: 2}, Yes},
		{FactDirtyFiles, "<=1", Value{Known: true, Num: 2}, No},
		{FactDirtyFiles, "!=2", Value{Known: true, Num: 3}, Yes},
		{FactDirtyFiles, ">0", Value{}, Maybe},
	} {
		c, err := ParseCond(tc.fact, tc.raw)
		if err != nil {
			t.Fatalf("%s %q: %v", tc.fact, tc.raw, err)
		}
		if got := c.Eval(tc.v); got != tc.want {
			t.Errorf("%s %q on %+v = %d, want %d", tc.fact, tc.raw, tc.v, got, tc.want)
		}
	}
	for _, bad := range [][2]string{{"moon", "true"}, {FactSSH, "maybe"}, {FactDirtyFiles, "lots"}, {FactDirtyFiles, ">-1"}, {FactDirtyFiles, ""}} {
		if _, err := ParseCond(bad[0], bad[1]); err == nil {
			t.Errorf("%v accepted", bad)
		}
	}
}

func TestGlob(t *testing.T) {
	for _, tc := range []struct {
		p, s string
		want bool
	}{
		{"main", "main", true},
		{"main", "Main", true},
		{"release/*", "release/1.2/x", true},
		{"*prod*", "eu-PROD-1", true},
		{"*prod*", "dev", false},
		{"a*b*c", "axxbyyc", true},
		{"a*b", "abc", false},
		{"*", "", true},
		{"", "", true},
		{"", "x", false},
	} {
		if got := globAny([]string{tc.p}, tc.s); got != tc.want {
			t.Errorf("%q ~ %q = %v", tc.p, tc.s, got)
		}
	}
}

func TestSubagentFact(t *testing.T) {
	p := (&fakeWorld{}).probes()
	for _, tc := range []struct {
		name string
		req  Request
		want Value
	}{
		{"subagent", Request{Subagent: true, AgentType: "researcher"}, Value{Known: true, Bool: true, Text: "researcher"}},
		{"main session", Request{}, Value{Known: true}},
		{"benign twin: a type alone is no subagent", Request{AgentType: "researcher"}, Value{Known: true, Text: "researcher"}},
	} {
		if got := p.Probe(context.Background(), FactSubagent, tc.req, testSettings()); got != tc.want {
			t.Errorf("%s: %+v, want %+v", tc.name, got, tc.want)
		}
	}
	if k, ok := KindOf(FactSubagent); !ok || k != KindBool {
		t.Errorf("KindOf = %v %v", k, ok)
	}
	if got := p.Probe(context.Background(), FactSubagent, Request{Subagent: true}, testSettings()); (Cond{Fact: FactSubagent, Want: true}).Eval(got) != Yes {
		t.Error("condition subagent: true does not hold")
	}
}
