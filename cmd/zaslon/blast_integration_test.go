package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// writeTree creates n files of size bytes in dir.
func writeTree(t *testing.T, dir string, n, size int) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(dir, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	for i := range n {
		name := filepath.Join(dir, "sub", "f"+string(rune('a'+i)))
		if err := os.WriteFile(name, make([]byte, size), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

func TestBlastRadiusEndToEnd(t *testing.T) {
	s := newSandbox(t)
	writeTree(t, filepath.Join(s.dir, "home"), 3, 100)

	t.Run("a deny for deleting the home directory carries the numbers", func(t *testing.T) {
		stdout, stderr, code := s.run(t, s.pre("Bash", `{"command":`+quote("rm -rf ~")+`}`), "hook", "pre")
		if code != 0 {
			t.Fatalf("exit %d: %s", code, stderr)
		}
		want := "Blast radius: would delete 3 files (300 B) under ~"
		if decision(t, stdout) != "deny" || !strings.Contains(stdout, want) {
			t.Errorf("answer %s lacks %q", stdout, want)
		}
	})
	t.Run("a target that cannot be known leaves the line out and the verdict as it was", func(t *testing.T) {
		stdout, _, _ := s.run(t, s.pre("Bash", `{"command":`+quote("rm -rf $UNKNOWN_DIR/x")+`}`), "hook", "pre")
		if decision(t, stdout) != "ask" || strings.Contains(stdout, "Blast radius") {
			t.Errorf("answer %s", stdout)
		}
	})
	t.Run("a benign twin runs no measurement and is allowed", func(t *testing.T) {
		stdout, _, _ := s.run(t, s.pre("Bash", `{"command":"rm -f build/out.o"}`), "hook", "pre")
		if strings.Contains(stdout, "Blast radius") || (stdout != "" && decision(t, stdout) != "") {
			t.Errorf("answer %s", stdout)
		}
	})
	t.Run("explain shows the same line", func(t *testing.T) {
		stdout, stderr, code := s.run(t, "", "explain", "rm -rf ~")
		if code != 0 {
			t.Fatalf("exit %d: %s", code, stderr)
		}
		if want := "blast radius: would delete 3 files (300 B) under ~"; !strings.Contains(stdout, want) {
			t.Errorf("explain lacks %q:\n%s", want, stdout)
		}
	})
}

func TestBlastRadiusOfGitDiscard(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the blast radius line of a git discard is not verified on Windows; the verdict does not depend on it")
	}
	s := newSandbox(t)
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	// The measurement runs git, which under the race detector on a busy CI
	// runner can take longer than the default 40ms budget. Running out of
	// budget drops the line by design, so the budget is lifted to its largest
	// value here and the test checks the line, not the runner's speed.
	if err := os.MkdirAll(filepath.Dir(s.configFile()), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(s.configFile(), []byte(slowRunnerConfig+"blast:\n  budget: 1s\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	git := func(args ...string) {
		t.Helper()
		cmd := exec.CommandContext(t.Context(), "git", append([]string{"-c", "user.name=t", "-c", "user.email=t@example.org"}, args...)...)
		cmd.Dir = s.project
		cmd.Env = s.env()
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	git("init", "-q")
	for _, n := range []string{"a.txt", "b.txt"} {
		if err := os.WriteFile(filepath.Join(s.project, n), []byte("one"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	git("add", ".")
	git("commit", "-q", "-m", "init")
	for _, n := range []string{"a.txt", "b.txt"} {
		if err := os.WriteFile(filepath.Join(s.project, n), []byte("two"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	stdout, _, _ := s.run(t, s.pre("Bash", `{"command":"git reset --hard"}`), "hook", "pre")
	if want := "Blast radius: would discard 2 modified files"; decision(t, stdout) != "ask" || !strings.Contains(stdout, want) {
		t.Errorf("answer %s lacks %q", stdout, want)
	}
}
