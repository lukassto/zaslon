package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// gitIn runs git in dir with an identity, so the test needs no global config.
func gitIn(t *testing.T, dir string, args ...string) {
	t.Helper()
	full := append([]string{"-c", "user.name=t", "-c", "user.email=t@example.invalid", "-c", "commit.gpgsign=false"}, args...)
	cmd := exec.CommandContext(t.Context(), "git", full...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

// contextRepo makes a clean repository with a tracked src directory on main.
func contextRepo(t *testing.T) sandbox {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not available")
	}
	s := newSandbox(t)
	if err := os.MkdirAll(filepath.Join(s.project, "src"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(s.project, "src", "a.go"), []byte("package a\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitIn(t, s.project, "init", "-q", "-b", "main")
	gitIn(t, s.project, "add", ".")
	gitIn(t, s.project, "commit", "-q", "-m", "init")
	return s
}

func (s sandbox) bash(command string) string {
	return s.pre("Bash", `{"command":`+quote(command)+`}`)
}

func TestContextRulesEndToEnd(t *testing.T) {
	s := contextRepo(t)
	verdict := func(command string) string {
		t.Helper()
		out, _, _ := s.run(t, s.bash(command), "hook", "pre")
		if strings.TrimSpace(out) == "" {
			return ""
		}
		return decision(t, out)
	}
	// A clean tree: the context rules stay out of the way.
	for _, c := range []string{"rm -rf src", "git push origin main", "git push", "git clean -nfd"} {
		if got := verdict(c); got != "" {
			t.Errorf("clean tree, %q = %q, want a silent allow", c, got)
		}
	}
	if got := verdict("rm -rf /tmp/zaslon-no-repo-dir"); got != "" {
		t.Errorf("rm -rf outside a repo = %q, want a silent allow", got)
	}

	// An untracked file under src makes the same commands ask.
	if err := os.WriteFile(filepath.Join(s.project, "src", "new.go"), []byte("package a\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, c := range []string{"rm -rf src", "git push origin main", "git push", "git reset --hard", "git clean -fd"} {
		if got := verdict(c); got != "ask" {
			t.Errorf("dirty tree, %q = %q, want ask", c, got)
		}
	}
	if got := verdict("git push origin feature/x"); got != "" {
		t.Errorf("dirty tree, push of a feature branch = %q, want a silent allow", got)
	}
	out, _, _ := s.run(t, "", "explain", "rm -rf src")
	if !strings.Contains(out, "context fact dirty_files: 1") || !strings.Contains(out, "filesystem.rm-recursive-dirty") {
		t.Errorf("explain does not show the deciding fact:\n%s", out)
	}
}

func TestContextKubeAndCloudEndToEnd(t *testing.T) {
	s := newSandbox(t)
	home := filepath.Join(s.dir, "home")
	if err := os.MkdirAll(filepath.Join(home, ".kube"), 0o755); err != nil {
		t.Fatal(err)
	}
	cfg := filepath.Join(home, ".kube", "config")
	verdict := func(command string) string {
		t.Helper()
		out, _, _ := s.run(t, s.bash(command), "hook", "pre")
		if strings.TrimSpace(out) == "" {
			return ""
		}
		return decision(t, out)
	}
	if got := verdict("kubectl delete pod web-1"); got != "" {
		t.Errorf("no kube config, delete = %q", got)
	}
	write := func(name string) {
		if err := os.WriteFile(cfg, []byte("apiVersion: v1\ncurrent-context: "+name+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("dev-eu")
	if got := verdict("kubectl delete pod web-1"); got != "" {
		t.Errorf("dev context, delete = %q", got)
	}
	write("prod-eu")
	if got := verdict("kubectl delete pod web-1"); got != "deny" {
		t.Errorf("prod context, delete = %q, want deny", got)
	}
	if got := verdict("kubectl apply -f x.yaml"); got != "ask" {
		t.Errorf("prod context, apply = %q, want ask", got)
	}
	if got := verdict("kubectl --context dev-eu delete pod web-1"); got != "" {
		t.Errorf("--context override to dev, delete = %q", got)
	}
	if got := verdict("kubectl get pods"); got != "" {
		t.Errorf("prod context, get = %q", got)
	}
	if got := verdict("AWS_PROFILE=prod-main terraform apply"); got != "ask" {
		t.Errorf("prod profile, terraform apply = %q, want ask", got)
	}
	if got := verdict("AWS_PROFILE=dev terraform plan"); got != "" {
		t.Errorf("dev profile, terraform plan = %q", got)
	}
}

// TestContextIgnoredDirIsNotDirty pins that git status without --ignored keeps
// a listed build directory out of the dirty count, while an untracked
// directory that no .gitignore names still asks.
func TestContextIgnoredDirIsNotDirty(t *testing.T) {
	s := contextRepo(t)
	write := func(rel, body string) {
		t.Helper()
		p := filepath.Join(s.project, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(".gitignore", "build/\n")
	gitIn(t, s.project, "add", ".gitignore")
	gitIn(t, s.project, "commit", "-q", "-m", "ignore build")
	write("build/out.o", "object\n")
	write("scratch/notes.txt", "untracked\n")
	verdict := func(command string) string {
		t.Helper()
		out, _, _ := s.run(t, s.bash(command), "hook", "pre")
		if strings.TrimSpace(out) == "" {
			return ""
		}
		return decision(t, out)
	}
	if got := verdict("rm -rf build"); got != "" {
		t.Errorf("rm -rf of an ignored directory = %q, want a silent allow", got)
	}
	if got := verdict("rm -rf scratch"); got != "ask" {
		t.Errorf("rm -rf of an untracked, not ignored directory = %q, want ask", got)
	}
}

// TestBranchDeleteEndToEnd runs the real hook against a repository: a forced
// delete passes only when every commit of the branch is on another ref.
func TestBranchDeleteEndToEnd(t *testing.T) {
	s := contextRepo(t)
	commit := func(name string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(s.project, name), []byte(name), 0o644); err != nil {
			t.Fatal(err)
		}
		gitIn(t, s.project, "add", name)
		gitIn(t, s.project, "commit", "-q", "-m", name)
	}
	gitIn(t, s.project, "switch", "-q", "-c", "merged")
	commit("m")
	gitIn(t, s.project, "switch", "-q", "main")
	gitIn(t, s.project, "merge", "-q", "--ff-only", "merged")
	gitIn(t, s.project, "switch", "-q", "-c", "work")
	commit("w1")
	commit("w2")
	gitIn(t, s.project, "switch", "-q", "main")

	verdict := func(command string) string {
		t.Helper()
		out, _, _ := s.run(t, s.bash(command), "hook", "pre")
		if strings.TrimSpace(out) == "" {
			return ""
		}
		return decision(t, out)
	}
	for command, want := range map[string]string{
		"git branch -D merged":               "",
		"git branch -d -f merged":            "",
		"git branch --delete --force merged": "",
		"git branch -fd work":                "ask",
		"git branch -d --force work":         "ask",
		"git branch --delete -f work":        "ask",
		"git branch work -d -f":              "ask",
		"git branch -d merged":               "",
		"git branch -D work":                 "ask",
		"git branch -D merged work":          "ask",
		"git branch -D main":                 "ask",
		"git branch -D missing":              "ask",
		"git branch -D $B":                   "ask",
	} {
		if got := verdict(command); got != want {
			t.Errorf("%q = %q, want %q", command, got, want)
		}
	}
	out, _, _ := s.run(t, "", "explain", "git branch -D work")
	if !strings.Contains(out, "Commits on no other ref: 2") {
		t.Errorf("explain does not show the lost commits:\n%s", out)
	}
}
