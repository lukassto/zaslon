package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/lukassto/zaslon/internal/testproc"
)

// runWithEnv runs the binary with extra variables in its environment.
func (s sandbox) runWithEnv(t *testing.T, extra []string, stdin string, args ...string) (stdout, stderr string, code int) {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), s.bin, args...)
	testproc.Isolate(cmd)
	cmd.Dir = s.project
	cmd.Env = append(s.env(), extra...)
	cmd.Stdin = strings.NewReader(stdin)
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	if err := cmd.Run(); err != nil {
		if ee, ok := err.(*exec.ExitError); ok { //nolint:errorlint // the test needs the exit code only
			return out.String(), errb.String(), ee.ExitCode()
		}
		t.Fatal(err)
	}
	return out.String(), errb.String(), 0
}

func zaslonHomeDir(t *testing.T, s sandbox) string {
	t.Helper()
	dir := filepath.Join(s.dir, "shadow")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestZaslonHomeEndToEnd(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("ZASLON_HOME needs user ids")
	}
	s := newSandbox(t)
	zh := zaslonHomeDir(t, s)
	env := []string{"ZASLON_HOME=" + zh}

	t.Run("state and audit land below it", func(t *testing.T) {
		stdout, stderr, code := s.runWithEnv(t, env, s.pre("Bash", `{"command":"ls"}`), "hook", "pre")
		if code != 0 || stdout != "" {
			t.Fatalf("exit %d, stdout %q, stderr %s", code, stdout, stderr)
		}
		if _, err := os.Stat(filepath.Join(zh, "state", "audit.jsonl")); err != nil {
			t.Errorf("no audit log below ZASLON_HOME: %v", err)
		}
		if _, err := os.Stat(filepath.Join(s.stateDir(), "audit.jsonl")); err == nil {
			t.Error("the audit log went to the default state directory")
		}
	})
	t.Run("the hook ignores ZASLON_STATE_DIR but not ZASLON_HOME", func(t *testing.T) {
		other := filepath.Join(s.dir, "other-state")
		s.runWithEnv(t, append(env, "ZASLON_STATE_DIR="+other), s.pre("Bash", `{"command":"ls"}`), "hook", "pre")
		if _, err := os.Stat(other); err == nil {
			t.Error("the hook obeyed ZASLON_STATE_DIR")
		}
	})
	t.Run("the tilde is the real home", func(t *testing.T) {
		stdout, _, _ := s.runWithEnv(t, env, s.pre("Bash", `{"command":"cat ~/.aws/credentials"}`), "hook", "pre")
		if got := decision(t, stdout); got != "deny" {
			t.Errorf("decision %q, want deny", got)
		}
	})
	t.Run("the directory is protected", func(t *testing.T) {
		for _, in := range []string{
			s.pre("Write", `{"file_path":`+quote(filepath.Join(zh, "policy.yml"))+`,"content":"x"}`),
			s.pre("Bash", `{"command":"echo x > `+filepath.Join(zh, "config.yml")+`"}`),
			s.pre("Bash", `{"command":"rm -rf `+zh+`"}`),
			s.pre("Bash", `{"command":"mv `+zh+` `+zh+`.old"}`),
		} {
			stdout, stderr, code := s.runWithEnv(t, env, in, "hook", "pre")
			if code != 0 {
				t.Fatalf("exit %d: %s", code, stderr)
			}
			if got := decision(t, stdout); got != "deny" && got != "ask" {
				t.Errorf("%s: decision %q, want ask or deny", in, got)
			}
		}
	})
	t.Run("an invalid value fails closed", func(t *testing.T) {
		bad := filepath.Join(s.dir, "open")
		if err := os.Mkdir(bad, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(bad, 0o777); err != nil { //nolint:gosec // the test needs a writable directory
			t.Fatal(err)
		}
		for _, v := range []string{bad, "relative/dir", filepath.Join(s.dir, "missing")} {
			stdout, stderr, code := s.runWithEnv(t, []string{"ZASLON_HOME=" + v}, s.pre("Bash", `{"command":"ls"}`), "hook", "pre")
			if code != 0 || decision(t, stdout) != "ask" {
				t.Errorf("%s: exit %d, stdout %q", v, code, stdout)
			}
			if !strings.Contains(stderr, "ZASLON_HOME is not usable") {
				t.Errorf("%s: stderr %q", v, stderr)
			}
		}
	})
	t.Run("doctor fails on an env block that sets it", func(t *testing.T) {
		settings := filepath.Join(s.dir, "home", ".claude", "settings.json")
		if err := os.MkdirAll(filepath.Dir(settings), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(settings, []byte(`{"env":{"ZASLON_HOME":"/tmp/x"}}`), 0o600); err != nil {
			t.Fatal(err)
		}
		stdout, _, _ := s.runWithEnv(t, env, "", "doctor")
		if !strings.Contains(stdout, "the hook honours ZASLON_HOME") {
			t.Errorf("doctor output lacks the finding:\n%s", stdout)
		}
	})
}
