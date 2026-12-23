package ctxfacts_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go.yaml.in/yaml/v3"

	"github.com/lukassto/zaslon/internal/ctxfacts"
	"github.com/lukassto/zaslon/internal/osfs"
)

// defaultSettings loads the context section of the shipped defaults, so the
// test runs with the words and limits users get.
func defaultSettings(t *testing.T) ctxfacts.Settings {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "policy", "data", "defaults.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Context ctxfacts.Settings `yaml:"context"`
	}
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	return doc.Context
}

func realProbes() *ctxfacts.Probes {
	git := osfs.Git{Env: os.Environ()}
	return &ctxfacts.Probes{
		Run: func(ctx context.Context, dir, _ string, args ...string) ([]byte, error) {
			out, _, err := git.Run(ctx, dir, args, 1<<20)
			return out, err
		},
		ReadFile: os.ReadFile,
		Exists:   func(p string) bool { _, err := os.Lstat(p); return err == nil },
		IsDir:    func(p string) bool { fi, err := os.Stat(p); return err == nil && fi.IsDir() },
	}
}

func git(t *testing.T, dir string, args ...string) {
	t.Helper()
	full := append([]string{"-c", "user.name=t", "-c", "user.email=t@example.invalid", "-c", "commit.gpgsign=false"}, args...)
	cmd := exec.CommandContext(t.Context(), "git", full...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_SYSTEM="+os.DevNull)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func commit(t *testing.T, dir, name string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(name), 0o600); err != nil {
		t.Fatal(err)
	}
	git(t, dir, "add", name)
	git(t, dir, "commit", "-q", "-m", name)
}

// branchRepo makes a repository on main with a merged branch (merged), a
// branch with two commits that only it has (work), and a branch with the
// same tip as merged (twin).
func branchRepo(t *testing.T) string {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not available")
	}
	dir := t.TempDir()
	git(t, dir, "init", "-q", "-b", "main")
	commit(t, dir, "a")
	git(t, dir, "switch", "-q", "-c", "merged")
	commit(t, dir, "m")
	git(t, dir, "switch", "-q", "main")
	git(t, dir, "merge", "-q", "--ff-only", "merged")
	git(t, dir, "switch", "-q", "-c", "work")
	commit(t, dir, "w1")
	commit(t, dir, "w2")
	git(t, dir, "switch", "-q", "main")
	return dir
}

func probe(t *testing.T, dir string, args ...string) ctxfacts.Value {
	t.Helper()
	s := defaultSettings(t)
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	req := ctxfacts.Request{Dir: dir, Args: args}
	req.ApplyGitGlobals(s.Git)
	return realProbes().Probe(ctx, ctxfacts.FactBranchUnmerged, req, s)
}

func TestBranchUnmergedMergedBranchLosesNothing(t *testing.T) {
	dir := branchRepo(t)
	for _, args := range [][]string{
		{"branch", "-D", "merged"},
		{"branch", "-d", "merged"},
		{"branch", "--delete", "--force", "merged"},
		{"branch", "-df", "merged"},
		{"branch", "-fd", "merged"},
		{"branch", "-d", "-f", "merged"},
		{"branch", "--force", "--delete", "merged"},
		{"branch", "-d", "--force", "merged"},
		{"branch", "--delete", "-f", "merged"},
		{"branch", "merged", "-d", "-f"},
		{"branch", "-fqd", "merged"},
		{"branch", "-D", "--", "merged"},
		{"-C", dir, "branch", "-D", "merged"},
	} {
		v := probe(t, dir, args...)
		if !v.Known || v.Num != 0 {
			t.Errorf("%v = %+v, want known 0", args, v)
		}
	}
}

func TestBranchUnmergedCountsLostCommits(t *testing.T) {
	dir := branchRepo(t)
	v := probe(t, dir, "branch", "-D", "work")
	if !v.Known || v.Num != 2 || v.Text != "2" {
		t.Fatalf("unmerged branch = %+v, want known 2", v)
	}
	// One unmerged branch among merged ones makes the whole delete count.
	v = probe(t, dir, "branch", "-D", "merged", "work")
	if !v.Known || v.Num != 2 {
		t.Fatalf("mixed delete = %+v, want known 2", v)
	}
}

func TestBranchUnmergedRemoteTrackingRefCounts(t *testing.T) {
	dir := branchRepo(t)
	git(t, dir, "update-ref", "refs/remotes/origin/work", "refs/heads/work")
	if v := probe(t, dir, "branch", "-D", "work"); !v.Known || v.Num != 0 {
		t.Fatalf("pushed branch = %+v, want known 0", v)
	}
	git(t, dir, "update-ref", "-d", "refs/remotes/origin/work")
	if v := probe(t, dir, "branch", "-D", "work"); !v.Known || v.Num != 2 {
		t.Fatalf("upstream gone = %+v, want known 2", v)
	}
}

func TestBranchUnmergedBranchesDeletedTogetherDoNotCoverEachOther(t *testing.T) {
	dir := branchRepo(t)
	git(t, dir, "branch", "twin", "work")
	if v := probe(t, dir, "branch", "-D", "work"); !v.Known || v.Num != 0 {
		t.Fatalf("one twin = %+v, want known 0", v)
	}
	if v := probe(t, dir, "branch", "-D", "work", "twin"); !v.Known || v.Num != 4 {
		t.Fatalf("both twins = %+v, want known 4", v)
	}
}

func TestBranchUnmergedUnknownCases(t *testing.T) {
	dir := branchRepo(t)
	git(t, dir, "worktree", "add", "-q", filepath.Join(t.TempDir(), "wt"), "merged")
	git(t, dir, "branch", "other", "main")
	for name, args := range map[string][]string{
		"current branch":      {"branch", "-D", "main"},
		"checked out in a wt": {"branch", "-D", "merged"},
		"missing":             {"branch", "-D", "nope"},
		"one missing":         {"branch", "-D", "other", "nope"},
		"variable":            {"branch", "-D", "$B"},
		"glob":                {"branch", "-D", "wor*"},
		"range":               {"branch", "-D", "main..work"},
		"revision suffix":     {"branch", "-D", "work^"},
		"option as name":      {"branch", "-D", "--", "-x"},
		"remote delete":       {"branch", "-D", "-r", "other"},
		"foreign option":      {"branch", "-D", "other", "-m", "x"},
		"no name":             {"branch", "-D"},
		"no delete flag":      {"branch", "-f", "other"},
		"other verb":          {"tag", "-D", "other"},
		"config global":       {"-c", "core.x=1", "branch", "-D", "other"},
		"namespace":           {"--namespace=n", "branch", "-D", "other"},
		"too many":            {"branch", "-D", "a", "b", "c", "d", "e", "f", "g", "h", "i"},
		"bad -C":              {"-C", "/no/such/dir", "branch", "-D", "other"},
	} {
		v := probe(t, dir, args...)
		if v.Known || v.Text != "?" {
			t.Errorf("%s: %v = %+v, want unknown with mark", name, args, v)
		}
	}
	if v := probe(t, dir, "branch", "-D", "other"); !v.Known || v.Num != 0 {
		t.Errorf("control = %+v, want known 0", v)
	}
}

func TestBranchUnmergedUnknownOutsideRepoAndOnGitEnv(t *testing.T) {
	dir := branchRepo(t)
	outside := t.TempDir()
	if v := probe(t, outside, "branch", "-D", "x"); v.Known {
		t.Errorf("outside a repo = %+v, want unknown", v)
	}
	s := defaultSettings(t)
	req := ctxfacts.Request{Dir: dir, Args: []string{"branch", "-D", "merged"}, Assigns: []string{"GIT_DIR=/elsewhere"}}
	if v := realProbes().Probe(t.Context(), ctxfacts.FactBranchUnmerged, req, s); v.Known {
		t.Errorf("GIT_DIR assignment = %+v, want unknown", v)
	}
}

func TestBranchUnmergedGitErrorIsUnknown(t *testing.T) {
	dir := branchRepo(t)
	p := realProbes()
	p.Run = func(context.Context, string, string, ...string) ([]byte, error) { return nil, os.ErrInvalid }
	req := ctxfacts.Request{Dir: dir, Args: []string{"branch", "-D", "merged"}}
	if v := p.Probe(t.Context(), ctxfacts.FactBranchUnmerged, req, defaultSettings(t)); v.Known {
		t.Errorf("git error = %+v, want unknown", v)
	}
	p.Run = func(context.Context, string, string, ...string) ([]byte, error) {
		return []byte(strings.Repeat("x", 1<<19)), nil
	}
	if v := p.Probe(t.Context(), ctxfacts.FactBranchUnmerged, req, defaultSettings(t)); v.Known {
		t.Errorf("cut-off output = %+v, want unknown", v)
	}
}

func TestBranchUnmergedTimeoutIsUnknown(t *testing.T) {
	dir := branchRepo(t)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	req := ctxfacts.Request{Dir: dir, Args: []string{"branch", "-D", "merged"}}
	if v := realProbes().Probe(ctx, ctxfacts.FactBranchUnmerged, req, defaultSettings(t)); v.Known {
		t.Errorf("expired context = %+v, want unknown", v)
	}
}

func probeFact(t *testing.T, fact, dir string, args ...string) ctxfacts.Value {
	t.Helper()
	s := defaultSettings(t)
	req := ctxfacts.Request{Dir: dir, Args: args}
	req.ApplyGitGlobals(s.Git)
	return realProbes().Probe(t.Context(), fact, req, s)
}

func TestBranchOverwriteLosesNothingWhenSafe(t *testing.T) {
	dir := branchRepo(t)
	for name, args := range map[string][]string{
		"target missing":      {"branch", "-M", "merged", "fresh"},
		"target on main":      {"branch", "-M", "work", "merged"},
		"copy":                {"branch", "-C", "merged", "fresh"},
		"-m -f":               {"branch", "-m", "-f", "work", "merged"},
		"--move --force":      {"branch", "--move", "--force", "work", "merged"},
		"-cf":                 {"branch", "-cf", "work", "merged"},
		"-fc":                 {"branch", "-fc", "work", "merged"},
		"--copy --force":      {"branch", "--copy", "--force", "work", "merged"},
		"flags after names":   {"branch", "work", "merged", "-M"},
		"not a move at all":   {"branch", "--list"},
		"global -C, delete":   {"-C", dir, "branch", "-d", "$B"},
		"one name, missing":   {"branch", "-M", "fresh"},
		"same source, target": {"branch", "-M", "work", "work"},
	} {
		if v := probeFact(t, ctxfacts.FactBranchOverwrite, dir, args...); !v.Known || v.Num != 0 {
			t.Errorf("%s: %v = %+v, want known 0", name, args, v)
		}
	}
}

func TestBranchOverwriteCountsLostCommits(t *testing.T) {
	dir := branchRepo(t)
	for name, args := range map[string][]string{
		"rename onto work":   {"branch", "-M", "merged", "work"},
		"copy onto work":     {"branch", "-C", "merged", "work"},
		"-m -f":              {"branch", "-m", "-f", "merged", "work"},
		"--move --force":     {"branch", "--move", "--force", "merged", "work"},
		"current onto work":  {"branch", "-M", "work"},
		"-C onto work":       {"-C", dir, "branch", "-C", "work"},
		"remote ref missing": {"branch", "-M", "merged", "work"},
	} {
		if v := probeFact(t, ctxfacts.FactBranchOverwrite, dir, args...); !v.Known || v.Num != 2 {
			t.Errorf("%s: %v = %+v, want known 2", name, args, v)
		}
	}
	// A remote-tracking ref that holds the commits makes the overwrite safe.
	git(t, dir, "update-ref", "refs/remotes/origin/work", "refs/heads/work")
	if v := probeFact(t, ctxfacts.FactBranchOverwrite, dir, "branch", "-M", "merged", "work"); !v.Known || v.Num != 0 {
		t.Errorf("pushed target = %+v, want known 0", v)
	}
}

func TestBranchOverwriteUnknownCases(t *testing.T) {
	dir := branchRepo(t)
	for name, args := range map[string][]string{
		"target checked out": {"branch", "-M", "work", "main"},
		"variable":           {"branch", "-M", "work", "$B"},
		"glob":               {"branch", "-M", "work", "w*"},
		"three names":        {"branch", "-M", "a", "b", "c"},
		"no name":            {"branch", "-M"},
		"foreign option":     {"branch", "-M", "work", "x", "-d"},
		"other verb":         {"tag", "-M", "work", "x"},
		"move, bad flag":     {"branch", "-m", "-q", "work", "x"},
		"config global":      {"-c", "core.x=1", "branch", "-M", "work", "x"},
	} {
		if v := probeFact(t, ctxfacts.FactBranchOverwrite, dir, args...); v.Known || v.Text != "?" {
			t.Errorf("%s: %v = %+v, want unknown with mark", name, args, v)
		}
	}
	git(t, dir, "switch", "-q", "--detach")
	if v := probeFact(t, ctxfacts.FactBranchOverwrite, dir, "branch", "-M", "work"); v.Known {
		t.Errorf("detached HEAD, one name = %+v, want unknown", v)
	}
}
