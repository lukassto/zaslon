package app

import (
	"context"
	"errors"
	"io/fs"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/lukassto/zaslon/internal/blast"
	"github.com/lukassto/zaslon/internal/hook"
	"github.com/lukassto/zaslon/internal/messages"
	"github.com/lukassto/zaslon/internal/policy"
)

var blastNow = time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)

// countFS serves an in-memory tree and counts every visit.
type countFS struct {
	m      fstest.MapFS
	errs   map[string]error
	visits int
}

func (f *countFS) Lstat(name string) (fs.FileInfo, error) {
	f.visits++
	if err := f.errs[name]; err != nil {
		return nil, err
	}
	return fs.Stat(f.m, strings.TrimPrefix(name, "/"))
}

func (f *countFS) ReadDirN(name string, n int) ([]fs.DirEntry, error) {
	f.visits++
	if err := f.errs[name]; err != nil {
		return nil, err
	}
	es, err := fs.ReadDir(f.m, strings.TrimPrefix(name, "/"))
	if len(es) > n {
		es = es[:n]
	}
	return es, err
}

type stubGit struct {
	out   string
	err   error
	calls int
	dir   string
	args  []string
}

func (g *stubGit) Run(_ context.Context, dir string, args []string, _ int) ([]byte, bool, error) {
	g.calls++
	g.dir, g.args = dir, args
	return []byte(g.out), false, g.err
}

type blastRig struct {
	ev    *Evaluator
	fs    *countFS
	git   *stubGit
	judge *fakeJudge
}

func newBlastRig(t *testing.T, limits blast.Limits, budget time.Duration) *blastRig {
	t.Helper()
	msg, err := messages.Default()
	if err != nil {
		t.Fatal(err)
	}
	r := &blastRig{
		fs: &countFS{m: fstest.MapFS{
			"work/proj/build/a.o":     {Data: make([]byte, 1536)},
			"work/proj/build/sub/b.o": {Data: make([]byte, 2048)},
			"work/proj/build/c.o":     {Data: make([]byte, 512)},
			"home/u/.ssh/config":      {Data: make([]byte, 1200), ModTime: blastNow.Add(-72 * time.Hour)},
		}, errs: map[string]error{}},
		git:   &stubGit{},
		judge: &fakeJudge{},
	}
	m := blast.Measurer{FS: r.fs, Git: r.git, Limits: limits, Now: func() time.Time { return blastNow }}
	r.ev, err = New(Deps{
		Judge: r.judge, Taint: &fakeTaint{}, Msg: msg, Blast: NewBlast(m, budget, msg),
		Call: CallContext{Home: "/home/u", ProjectDir: "/work/proj"},
	})
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func blastLimits() blast.Limits {
	return blast.Limits{MaxEntries: 100, MaxDepth: 8, MaxGitBytes: 1 << 20, GitCap: 1000}
}

func bashInput(cmd string) hook.Input {
	return hook.Input{
		HookEventName: hook.EventPreToolUse, ToolName: "Bash", Cwd: "/work/proj",
		ToolInput: map[string]any{"command": cmd},
	}
}

func TestBlastLine(t *testing.T) {
	tests := []struct {
		name    string
		kind    string
		verdict policy.Verdict
		in      hook.Input
		gitOut  string
		want    string
	}{
		{"rm tree", blast.KindPathTree, policy.Ask, bashInput("rm -rf build"), "", "would delete 3 files (4.0 KB) under ./build"},
		{"rm of two paths names only the first", blast.KindPathTree, policy.Deny, bashInput("rm -rf build/sub build/c.o"), "", "would delete 2 files (2.5 KB) under ./build/sub and 1 more paths"},
		{"mv counts the sources only", blast.KindPathTree, policy.Ask, bashInput("mv build /tmp/x"), "", "would move 3 files (4.0 KB) from ./build"},
		{"chmod recursive", blast.KindPathTree, policy.Ask, bashInput("chmod -R 777 build"), "", "chmod would touch 3 files under ./build"},
		{"star in the working directory", blast.KindPathTree, policy.Ask, bashInput("rm -rf *"), "", "would delete 3 files (4.0 KB) under ./*"},
		{"dot slash star", blast.KindPathTree, policy.Ask, bashInput("rm -rf ./*"), "", "would delete 3 files (4.0 KB) under ./*"},
		{"directory star", blast.KindPathTree, policy.Ask, bashInput("rm -rf build/*"), "", "would delete 3 files (4.0 KB) under ./build/*"},
		{"dot star skips nothing hidden here", blast.KindPathTree, policy.Ask, bashInput("rm -rf build/*.o"), "", "would delete 2 files (2.0 KB) under ./build/*.o"},
		{"single file", blast.KindPathTree, policy.Ask, bashInput("rm build/c.o"), "", "would delete 1 file (512 B) under ./build/c.o"},
		{"git clean", blast.KindGitDirty, policy.Ask, bashInput("git clean -fd"), "?? a\x00?? b\x00 M c\x00", "git clean would remove 2 untracked files"},
		{"git reset hard", blast.KindGitDirty, policy.Ask, bashInput("git reset --hard"), "?? a\x00 M c\x00", "would discard 1 modified file"},
		{"force push", blast.KindGitRewrite, policy.Deny, bashInput("git push --force origin main"), "4\n", "force push would rewrite 4 commits on origin/main"},
		{"force push with a plus refspec", blast.KindGitRewrite, policy.Deny, bashInput("git push origin +HEAD:refs/heads/main"), "1\n", "force push would rewrite 1 commit on origin/main"},
		{"overwrite through a file tool", blast.KindFileOverwrite, policy.Ask, hook.Input{ToolName: "Write", Cwd: "/work/proj", ToolInput: map[string]any{"file_path": "/home/u/.ssh/config"}}, "", "would overwrite ~/.ssh/config (exists, 1.2 KB, modified 3 days ago)"},
		{"overwrite through a redirect", blast.KindFileOverwrite, policy.Ask, bashInput("echo x > ~/.ssh/config"), "", "would overwrite ~/.ssh/config (exists, 1.2 KB, modified 3 days ago)"},
		{"new file", blast.KindFileOverwrite, policy.Ask, bashInput("echo x > ~/.bashrc"), "", "would create ~/.bashrc (does not exist yet)"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newBlastRig(t, blastLimits(), time.Second)
			r.git.out = tt.gitOut
			r.judge.d = policy.Decision{Verdict: tt.verdict, RuleID: "x.y", Reason: "r", Blast: tt.kind}
			got := r.ev.PreToolUse(context.Background(), tt.in)
			if got.Blast != tt.want {
				t.Errorf("Blast = %q, want %q", got.Blast, tt.want)
			}
		})
	}
}

func TestBlastGoldenReason(t *testing.T) {
	r := newBlastRig(t, blastLimits(), time.Second)
	r.judge.d = policy.Decision{Verdict: policy.Ask, RuleID: "filesystem.rm-recursive-risky", Reason: "Recursive delete", Blast: blast.KindPathTree}
	got := hook.FormatReason(r.ev.PreToolUse(context.Background(), bashInput("rm -rf build")), "")
	want := "zaslon: ask [filesystem.rm-recursive-risky] Recursive delete.\nBlast radius: would delete 3 files (4.0 KB) under ./build"
	if got != want {
		t.Errorf("reason:\n%s\nwant:\n%s", got, want)
	}
}

func TestBlastCapsSayAtLeast(t *testing.T) {
	l := blastLimits()
	l.MaxEntries = 2
	r := newBlastRig(t, l, time.Second)
	r.judge.d = policy.Decision{Verdict: policy.Ask, RuleID: "x.y", Reason: "r", Blast: blast.KindPathTree}
	got := r.ev.PreToolUse(context.Background(), bashInput("rm -rf build")).Blast
	if !strings.HasPrefix(got, "would delete at least ") {
		t.Errorf("Blast = %q, want a lower bound", got)
	}
}

func TestBlastDropsTheLine(t *testing.T) {
	tests := []struct {
		name   string
		in     hook.Input
		kind   string
		budget time.Duration
		setup  func(*blastRig)
	}{
		{"permission error", bashInput("rm -rf build"), blast.KindPathTree, time.Second, func(r *blastRig) { r.fs.errs["/work/proj/build/sub"] = errors.New("permission denied") }},
		{"missing target", bashInput("rm -rf nothing"), blast.KindPathTree, time.Second, nil},
		{"glob in a directory part", bashInput("rm -rf */a.o"), blast.KindPathTree, time.Second, nil},
		{"dynamic operand", bashInput(`rm -rf "$DIR"`), blast.KindPathTree, time.Second, nil},
		{"directory without a recursive flag", bashInput("rm build"), blast.KindPathTree, time.Second, nil},
		{"no budget", bashInput("rm -rf build"), blast.KindPathTree, 0, nil},
		{"git failure", bashInput("git clean -fd"), blast.KindGitDirty, time.Second, func(r *blastRig) { r.git.err = errors.New("not a repository") }},
		{"force push without a refspec", bashInput("git push --force origin"), blast.KindGitRewrite, time.Second, nil},
		{"unsafe branch name", bashInput("git push --force origin --upload-pack=x:y"), blast.KindGitRewrite, time.Second, nil},
		{"unknown kind", bashInput("rm -rf build"), "nonsense", time.Second, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newBlastRig(t, blastLimits(), tt.budget)
			r.git.out = "3\n"
			if tt.setup != nil {
				tt.setup(r)
			}
			r.judge.d = policy.Decision{Verdict: policy.Ask, RuleID: "x.y", Reason: "r", Blast: tt.kind}
			got := r.ev.PreToolUse(context.Background(), tt.in)
			if got.Blast != "" || got.Verdict != hook.VerdictAsk {
				t.Errorf("got verdict %q and line %q, want ask with no line", got.Verdict, got.Blast)
			}
		})
	}
}

func TestBlastNeverRunsForBenignTwins(t *testing.T) {
	tests := []struct {
		name string
		d    policy.Decision
	}{
		{"allow", policy.Decision{Verdict: policy.Allow, RuleID: "zaslon.default-allow", Blast: blast.KindPathTree}},
		{"ask of a rule without a blast kind", policy.Decision{Verdict: policy.Ask, RuleID: "x.y", Reason: "r"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newBlastRig(t, blastLimits(), time.Second)
			r.judge.d = tt.d
			got := r.ev.PreToolUse(context.Background(), bashInput("rm -rf build"))
			if got.Blast != "" || r.fs.visits != 0 || r.git.calls != 0 {
				t.Errorf("line %q, %d file visits, %d git runs; want none", got.Blast, r.fs.visits, r.git.calls)
			}
		})
	}
}

func TestBlastGitRunsInTheNamedDirectory(t *testing.T) {
	r := newBlastRig(t, blastLimits(), time.Second)
	r.judge.d = policy.Decision{Verdict: policy.Ask, RuleID: "x.y", Reason: "r", Blast: blast.KindGitDirty}
	r.ev.PreToolUse(context.Background(), bashInput("git -C sub reset --hard"))
	if r.git.dir != "/work/proj/sub" {
		t.Errorf("git ran in %q", r.git.dir)
	}
}

func TestBlastNumbers(t *testing.T) {
	for n, want := range map[int]string{0: "0", 999: "999", 1000: "1,000", 1903: "1,903", 1234567: "1,234,567"} {
		if got := groupDigits(n); got != want {
			t.Errorf("groupDigits(%d) = %q, want %q", n, got, want)
		}
	}
	b := NewBlast(blast.Measurer{}, time.Second, mustMessages(t))
	for n, want := range map[int64]string{0: "0 B", 1023: "1023 B", 1024: "1.0 KB", 12 << 20: "12 MB", 5 << 30: "5.0 GB"} {
		if got := b.size(n); got != want {
			t.Errorf("size(%d) = %q, want %q", n, got, want)
		}
	}
	for d, want := range map[time.Duration]string{10 * time.Second: "just now", time.Minute: "1 minute ago", 5 * time.Hour: "5 hours ago", 48 * time.Hour: "2 days ago"} {
		if got := b.age(d); got != want {
			t.Errorf("age(%v) = %q, want %q", d, got, want)
		}
	}
}

func mustMessages(t *testing.T) messages.Messages {
	t.Helper()
	m, err := messages.Default()
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func TestBlastGitFollowsGlobalOptions(t *testing.T) {
	tests := []struct {
		name, cmd, dir string
		args           []string
	}{
		{"-C", "git -C sub reset --hard", "/work/proj/sub", nil},
		{"-C chain", "git -C /a -C b reset --hard", "/a/b", nil},
		{"git-dir and work-tree", "git --git-dir=/r/.git --work-tree=/r reset --hard", "/r", []string{"--git-dir=/r/.git", "--work-tree=/r"}},
		{"git-dir only", "git --git-dir /r/.git clean -fd", "/work/proj", []string{"--git-dir=/r/.git"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newBlastRig(t, blastLimits(), time.Second)
			r.git.out = "?? a\x00"
			r.judge.d = policy.Decision{Verdict: policy.Ask, RuleID: "x.y", Reason: "r", Blast: blast.KindGitDirty}
			r.ev.PreToolUse(context.Background(), bashInput(tt.cmd))
			if r.git.dir != tt.dir {
				t.Errorf("dir = %q, want %q", r.git.dir, tt.dir)
			}
			for i, a := range tt.args {
				if i >= len(r.git.args) || r.git.args[i] != a {
					t.Errorf("args = %v, want prefix %v", r.git.args, tt.args)
				}
			}
		})
	}
}
