package doctor

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/lukassto/zaslon/internal/osfs"
	"github.com/lukassto/zaslon/internal/settings"
)

// moduleRoot finds the directory with go.mod above the test.
func moduleRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("no go.mod above the test")
		}
		dir = parent
	}
}

// buildBinary compiles the real zaslon binary into a directory that only the
// owner can write, like an installed one.
func buildBinary(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	name := "zaslon"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	bin := filepath.Join(dir, name)
	cmd := exec.CommandContext(t.Context(), "go", "build", "-o", bin, "./cmd/zaslon")
	cmd.Dir = moduleRoot(t)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	return bin
}

func dirEntries(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return names
}

// integrationEnv is a doctor environment on the real disk: a temporary HOME
// with a settings file that registers bin, the real runner, no managed
// settings of this machine.
func integrationEnv(t *testing.T, home, bin string) Env {
	t.Helper()
	cfg := settings.MustDefaults()
	doc, err := cfg.Install(nil, settings.Options{Binary: bin, OnFailureBlock: true})
	if err != nil {
		t.Fatal(err)
	}
	path := cfg.UserFile(home, "")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, doc, 0o600); err != nil {
		t.Fatal(err)
	}
	return Env{
		FS: osfs.FS{}, Runner: &fakeRunner{out: "2.1.300"}, Hook: ExecCommandRunner{}, Getenv: os.Getenv,
		TempDir: func(pattern string) (string, func(), error) {
			dir, err := os.MkdirTemp("", pattern)
			return dir, func() { _ = os.RemoveAll(dir) }, err
		},
		Home: home, ProjectDir: t.TempDir(), GOOS: "no-managed-dir",
	}
}

// TestSelftestRealBinary builds the real binary, registers it in a settings
// file below a temporary HOME and lets doctor run its self test against it. The
// user's own state and audit locations are set to directories that must stay
// empty, which proves the hook ran against the temporary ones.
func TestSelftestRealBinary(t *testing.T) {
	if testing.Short() {
		t.Skip("builds the binary")
	}
	bin := buildBinary(t)
	home := t.TempDir()
	realState, realConfig := t.TempDir(), t.TempDir()
	t.Setenv("ZASLON_STATE_DIR", realState)
	t.Setenv("ZASLON_AUDIT_FILE", filepath.Join(realState, "audit.jsonl"))
	t.Setenv("XDG_CONFIG_HOME", realConfig)
	t.Setenv("HOME", home)

	env := integrationEnv(t, home, bin)
	before := dirEntries(t, home)
	got := runHost(t, env)[IDSelftest]
	if got.Status != OK {
		t.Fatalf("self test against the real binary: %+v", got)
	}
	if !strings.Contains(got.Detail, bin) {
		t.Errorf("detail %q does not name the binary", got.Detail)
	}
	for _, dir := range []string{realState, realConfig} {
		if names := dirEntries(t, dir); len(names) != 0 {
			t.Errorf("the self test touched %s: %v", dir, names)
		}
	}
	if after := dirEntries(t, home); strings.Join(after, ",") != strings.Join(before, ",") {
		t.Errorf("the self test changed the home directory: %v -> %v", before, after)
	}
}

// TestSelftestRealBinaryBroken registers things that are not the hook.
func TestSelftestRealBinaryBroken(t *testing.T) {
	if testing.Short() || runtime.GOOS == "windows" {
		t.Skip("builds the binary and needs a POSIX shell")
	}
	tests := []struct {
		name string
		make func(dir string) string
		want string
	}{
		{"missing", func(dir string) string { return filepath.Join(dir, "zaslon") }, "could not be started"},
		{"exits non-zero", func(dir string) string { return script(t, dir, "exit 3") }, "exited with code 3"},
		{"prints text", func(dir string) string { return script(t, dir, "echo hello") }, "not a JSON hook response: hello"},
		{"allows everything", func(dir string) string { return script(t, dir, "cat >/dev/null") }, "allows a call that reads credentials"},
		{"not executable", func(dir string) string {
			p := filepath.Join(dir, "zaslon")
			if err := os.WriteFile(p, []byte("#!/bin/sh\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			return p
		}, "could not be started"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			env := integrationEnv(t, t.TempDir(), tt.make(dir))
			got := runHost(t, env)[IDSelftest]
			if got.Status != Fail || !strings.Contains(got.Detail, tt.want) {
				t.Errorf("want a failure with %q, got %+v", tt.want, got)
			}
		})
	}
}

// script writes an executable named zaslon that runs body.
func script(t *testing.T, dir, body string) string {
	t.Helper()
	p := filepath.Join(dir, "zaslon")
	if err := os.WriteFile(p, []byte("#!/bin/sh\n"+body+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	return p
}
