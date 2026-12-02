package osfs

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestReadDirN(t *testing.T) {
	dir := t.TempDir()
	for _, n := range []string{"a", "b", "c", "d"} {
		if err := os.WriteFile(filepath.Join(dir, n), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	got, err := FS{}.ReadDirN(dir, 3)
	if err != nil || len(got) != 3 {
		t.Fatalf("got %d entries, %v; want 3", len(got), err)
	}
	all, err := FS{}.ReadDirN(dir, 10)
	if err != nil || len(all) != 4 {
		t.Fatalf("got %d entries, %v; want 4", len(all), err)
	}
	if _, err := (FS{}).ReadDirN(filepath.Join(dir, "none"), 1); err == nil {
		t.Fatal("a missing directory must fail")
	}
}

func requireGit(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
}

func TestGitRun(t *testing.T) {
	requireGit(t)
	dir := t.TempDir()
	if _, _, err := (Git{Env: os.Environ()}).Run(context.Background(), dir, []string{"init", "-q"}, 1<<10); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "x"), []byte("hi"), 0o600); err != nil {
		t.Fatal(err)
	}
	out, truncated, err := Git{Env: os.Environ()}.Run(context.Background(), dir, []string{"status", "--porcelain=v1", "-z"}, 1<<10)
	if err != nil || truncated || !strings.HasPrefix(string(out), "?? x") {
		t.Fatalf("got %q, %v, %v", out, truncated, err)
	}
}

func TestGitRunLimitAndFailure(t *testing.T) {
	requireGit(t)
	dir := t.TempDir()
	if _, _, err := (Git{Env: os.Environ()}).Run(context.Background(), dir, []string{"init", "-q"}, 1<<10); err != nil {
		t.Fatal(err)
	}
	out, truncated, err := Git{Env: os.Environ()}.Run(context.Background(), dir, []string{"config", "--list", "--show-origin"}, 5)
	if err != nil || !truncated || len(out) != 5 {
		t.Fatalf("limit: got %d bytes, truncated %v, %v", len(out), truncated, err)
	}
	if _, _, err := (Git{Env: os.Environ()}).Run(context.Background(), t.TempDir(), []string{"rev-list", "--count", "HEAD"}, 10); err == nil {
		t.Fatal("outside a repository git must fail")
	}
}

func TestGitRunDeadline(t *testing.T) {
	requireGit(t)
	ctx, cancel := context.WithTimeout(context.Background(), time.Nanosecond)
	defer cancel()
	<-ctx.Done()
	if _, _, err := (Git{Env: os.Environ()}).Run(ctx, t.TempDir(), []string{"status"}, 10); err == nil {
		t.Fatal("an expired context must fail")
	}
}
