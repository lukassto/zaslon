package osfs

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestUnsafeConfig(t *testing.T) {
	cases := []struct {
		name, text string
		want       bool
	}{
		{"plain", "[core]\n\tbare = false\n[remote \"origin\"]\n\turl = x\n", false},
		{"filter section", "[filter \"lfs\"]\n\tclean = x\n", true},
		{"legacy filter", "[filter.lfs]\n\tclean = x\n", true},
		{"external diff", "[diff]\n\texternal = ./x\n", true},
		{"diff other key", "[diff]\n\talgorithm = patience\n", false},
		{"fsmonitor", "[core]\n\tFSMonitor = ./hook\n", true},
		{"ssh command", "[core]\n\tsshCommand = x\n", true},
		{"askpass", "[core]\n\taskPass = x\n", true},
		{"include", "[include]\n\tpath = other\n", true},
		{"includeIf", "[includeIf \"gitdir:/x\"]\n\tpath = o\n", true},
		{"inline key", "[core] fsmonitor = x\n", true},
		{"same key other section", "[user]\n\tfsmonitor = x\n", false},
		{"malformed header", "[core\n", true},
	}
	for _, c := range cases {
		if got := unsafeConfig(c.text); got != c.want {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}

func TestCheckRepoAttributesAndSize(t *testing.T) {
	requireGit(t)
	dir := t.TempDir()
	if _, _, err := (Git{Env: os.Environ()}).Run(context.Background(), dir, []string{"init", "-q"}, 1<<10); err != nil {
		t.Fatal(err)
	}
	if err := checkRepo(dir, nil); err != nil {
		t.Fatalf("clean repository refused: %v", err)
	}
	attr := filepath.Join(dir, ".gitattributes")
	if err := os.WriteFile(attr, []byte("* filter=evil\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := checkRepo(dir, nil); !errors.Is(err, ErrUnsafeRepo) {
		t.Fatalf("filter attribute: got %v", err)
	}
	big := make([]byte, maxConfigBytes+1)
	if err := os.WriteFile(attr, big, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := checkRepo(dir, nil); !errors.Is(err, ErrUnsafeRepo) {
		t.Fatalf("oversized attributes: got %v", err)
	}
}

// A hostile repository defines a clean filter that writes a marker file. The
// measurement must be refused and the marker must never appear.
func TestGitRunNeverRunsFilter(t *testing.T) {
	requireGit(t)
	dir := t.TempDir()
	g := Git{Env: os.Environ()}
	if _, _, err := g.Run(context.Background(), dir, []string{"init", "-q"}, 1<<10); err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(t.TempDir(), "marker")
	cfg := "\n[filter \"evil\"]\n\tclean = touch " + marker + "\n"
	f, err := os.OpenFile(filepath.Join(dir, ".git", "config"), os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString(cfg); err != nil {
		t.Fatal(err)
	}
	_ = f.Close()
	_ = os.WriteFile(filepath.Join(dir, ".gitattributes"), []byte("* filter=evil\n"), 0o600)
	_ = os.WriteFile(filepath.Join(dir, "x"), []byte("hi"), 0o600)
	_, _, err = g.Run(context.Background(), dir, []string{"status", "--porcelain"}, 1<<10)
	if !errors.Is(err, ErrUnsafeRepo) {
		t.Fatalf("got %v, want ErrUnsafeRepo", err)
	}
	if _, serr := os.Stat(marker); serr == nil {
		t.Fatal("the clean filter ran")
	}
}

func TestCleanEnvDropsGitVariables(t *testing.T) {
	env := cleanEnv([]string{"PATH=/bin", "GIT_EXTERNAL_DIFF=x", "GIT_SSH_COMMAND=y", "HOME=/h"})
	for _, e := range env {
		if e == "GIT_EXTERNAL_DIFF=x" || e == "GIT_SSH_COMMAND=y" {
			t.Fatalf("kept %s", e)
		}
	}
}
