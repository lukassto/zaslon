package main

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
)

// fixture builds a repository root with one data source and a fake lister.
func fixture(t *testing.T) (string, env) {
	t.Helper()
	root := t.TempDir()
	for name, data := range map[string]string{
		"scripts/notices/data-sources.yml": goodSource,
		"third_party/demo/LICENSE":         mitText,
		"data/demo.json":                   "{}",
		"data/other.json":                  "{}",
	} {
		p := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	l := &fakeLister{byPlatform: map[string][]listedPackage{}}
	for _, p := range []string{"linux", "darwin", "windows"} {
		l.byPlatform[p] = basePackages()
	}
	mods := func(dir string) fs.FS {
		return fstest.MapFS{"LICENSE": file(mitText)}
	}
	return root, env{root: root, lister: l, modules: mods}
}

func TestRunWriteThenCheck(t *testing.T) {
	root, e := fixture(t)
	var stderr bytes.Buffer
	if code := run(context.Background(), []string{"-root", root}, e, &stderr); code != 0 {
		t.Fatalf("write failed: %s", stderr.String())
	}
	for _, out := range []string{"THIRD_PARTY_NOTICES.md", "internal/notices/THIRD_PARTY_NOTICES.md"} {
		data, err := os.ReadFile(filepath.Join(root, out))
		if err != nil || !strings.Contains(string(data), "ex.test/a") {
			t.Fatalf("%s: %v", out, err)
		}
	}
	if code := run(context.Background(), []string{"-root", root, "--check"}, e, &stderr); code != 0 {
		t.Fatalf("check failed on fresh output: %s", stderr.String())
	}
	stale := filepath.Join(root, "internal/notices/THIRD_PARTY_NOTICES.md")
	if err := os.WriteFile(stale, []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	stderr.Reset()
	if code := run(context.Background(), []string{"-root", root, "-check"}, e, &stderr); code != 1 || !strings.Contains(stderr.String(), "internal/notices") {
		t.Fatalf("check should fail for a stale copy, code %d: %s", code, stderr.String())
	}
	if err := os.Remove(stale); err != nil {
		t.Fatal(err)
	}
	if code := run(context.Background(), []string{"-root", root, "-check"}, e, &stderr); code != 1 {
		t.Fatal("check should fail for a missing copy")
	}
}

func TestRunReportsEveryBadModule(t *testing.T) {
	root, e := fixture(t)
	e.modules = func(string) fs.FS { return fstest.MapFS{"LICENSE": file("Do what you want.")} }
	var stderr bytes.Buffer
	if code := run(context.Background(), []string{"-root", root}, e, &stderr); code != 1 {
		t.Fatalf("code %d", code)
	}
	for _, m := range []string{"ex.test/a", "ex.test/b"} {
		if !strings.Contains(stderr.String(), m) {
			t.Errorf("error does not name %s: %s", m, stderr.String())
		}
	}
	if _, err := os.Stat(filepath.Join(root, "THIRD_PARTY_NOTICES.md")); err == nil {
		t.Error("nothing may be written when a module fails")
	}
}

func TestRunErrors(t *testing.T) {
	root, e := fixture(t)
	var stderr bytes.Buffer
	if code := run(context.Background(), []string{"-nope"}, e, &stderr); code != 2 {
		t.Fatalf("usage error code %d", code)
	}
	e.lister = &fakeLister{err: errors.New("boom")}
	if code := run(context.Background(), []string{"-root", root}, e, &stderr); code != 1 {
		t.Fatal("expected a lister failure")
	}
	if err := os.Remove(filepath.Join(root, "scripts/notices/data-sources.yml")); err != nil {
		t.Fatal(err)
	}
	if code := run(context.Background(), []string{"-root", root}, e, &stderr); code != 1 {
		t.Fatal("expected a missing data sources failure")
	}
}

func TestWriteFailure(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "blocker"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := write(root, []string{"blocker/out.md"}, "x"); err == nil {
		t.Fatal("expected a directory error")
	}
	if err := os.Mkdir(filepath.Join(root, "dir"), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := write(root, []string{"dir"}, "x"); err == nil {
		t.Fatal("expected a write error")
	}
}

// TestRepositoryNoticesAreCurrent runs the real go tool against this
// repository: the committed notices must match and every licence must pass.
func TestRepositoryNoticesAreCurrent(t *testing.T) {
	if testing.Short() {
		t.Skip("runs the go tool")
	}
	var stderr bytes.Buffer
	if code := run(context.Background(), []string{"-root", "../..", "--check"}, env{}, &stderr); code != 0 {
		t.Fatalf("notices are not current: %s", stderr.String())
	}
}
