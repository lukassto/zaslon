package runenv

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func env(goos string, exec ExecFunc) Env {
	return Env{
		Exec: exec, GOOS: goos, GOARCH: "arm64", Go: "go1", Root: "/r",
		Getenv:   func(k string) string { return map[string]string{"EVAL_IMAGE_DIGEST": "sha256:abc"}[k] },
		ReadFile: func(string) ([]byte, error) { return []byte("processor : 0\nmodel name\t: Fast CPU\n"), nil },
	}
}

func TestCollect(t *testing.T) {
	ok := func(_ context.Context, _, name string, _ ...string) ([]byte, error) { return []byte(" M1 Max\n"), nil }
	i := env("darwin", ok).Collect(context.Background())
	if i.CPU != "M1 Max" || i.ImageDigest != "sha256:abc" || i.OS != "darwin" || i.GoVersion != "go1" {
		t.Fatalf("%+v", i)
	}
	if i := env("linux", ok).Collect(context.Background()); i.CPU != "Fast CPU" {
		t.Fatalf("%+v", i)
	}
	bad := func(context.Context, string, string, ...string) ([]byte, error) { return nil, errors.New("x") }
	if i := env("darwin", bad).Collect(context.Background()); i.CPU != "unknown" {
		t.Fatal("cpu")
	}
	e := env("linux", bad)
	e.ReadFile = func(string) ([]byte, error) { return []byte("nothing"), nil }
	e.Getenv = func(string) string { return "" }
	if i := e.Collect(context.Background()); i.CPU != "unknown" || i.ImageDigest != "unknown" {
		t.Fatalf("%+v", i)
	}
	if env("plan9", bad).cpu(context.Background()) != "unknown" {
		t.Fatal("other os")
	}
}

func TestGit(t *testing.T) {
	var gotArgs []string
	e := env("linux", func(_ context.Context, dir, name string, args ...string) ([]byte, error) {
		gotArgs = append([]string{dir, name}, args...)
		if args[0] == "rev-parse" {
			return []byte("abc123\n"), nil
		}
		return []byte(" M internal/policy/a.go\n?? internal/policy/b.go\n"), nil
	})
	c, err := e.GitCommit(context.Background())
	if err != nil || c != "abc123" {
		t.Fatal(err)
	}
	d, err := e.DirtyPaths(context.Background(), []string{"internal/policy"})
	if err != nil || len(d) != 2 || !strings.Contains(strings.Join(gotArgs, " "), "--untracked-files=all -- internal/policy") {
		t.Fatalf("%v %v", err, gotArgs)
	}
	fail := env("linux", func(context.Context, string, string, ...string) ([]byte, error) { return nil, errors.New("no git") })
	if _, err := fail.GitCommit(context.Background()); err == nil {
		t.Fatal("commit")
	}
	if _, err := fail.DirtyPaths(context.Background(), nil); err == nil {
		t.Fatal("dirty")
	}
	empty := env("linux", func(context.Context, string, string, ...string) ([]byte, error) { return []byte("\n"), nil })
	if _, err := empty.GitCommit(context.Background()); err == nil {
		t.Fatal("empty commit")
	}
	if d, _ := empty.DirtyPaths(context.Background(), nil); len(d) != 0 {
		t.Fatal("clean")
	}
}
