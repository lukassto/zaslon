//go:build !windows

// The popup runs on macOS. Its runtime tests need a POSIX host (/bin/sh, flock,
// executable scripts); on Windows the popup refuses to run, see store/sys_other.go.

package proc

import (
	"errors"
	"strings"
	"testing"
	"time"
)

const second = time.Second

func TestRunCapturesOutputAndExitCode(t *testing.T) {
	tests := map[string]struct {
		args []string
		want Result
	}{
		"stdout":      {[]string{"/bin/echo", "hello"}, Result{Stdout: "hello\n"}},
		"exit code":   {[]string{"/bin/sh", "-c", "exit 3"}, Result{Code: 3}},
		"stderr":      {[]string{"/bin/sh", "-c", "echo out; echo err >&2; exit 1"}, Result{Code: 1, Stdout: "out\n", Stderr: "err\n"}},
		"no output":   {[]string{"/usr/bin/true"}, Result{}},
		"false":       {[]string{"/usr/bin/false"}, Result{Code: 1}},
		"empty arg":   {[]string{"/bin/echo", "", "x"}, Result{Stdout: " x\n"}},
		"unicode arg": {[]string{"/bin/echo", "äö"}, Result{Stdout: "äö\n"}},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			got, err := Run(tc.args, 5*second)
			if err != nil || got != tc.want {
				t.Errorf("got %+v err %v, want %+v", got, err, tc.want)
			}
		})
	}
}

// The arguments reach the program as they are. No shell reads them, so
// metacharacters are text.
func TestRunStartsNoShell(t *testing.T) {
	payload := `; echo injected && $(echo sub) | cat > /dev/null \` + "`id`" + ` *`
	got, err := Run([]string{"/bin/echo", payload}, 5*second)
	if err != nil || got.Stdout != payload+"\n" {
		t.Errorf("got %q err %v", got.Stdout, err)
	}
	got, err = Run([]string{"/bin/echo", "*"}, 5*second)
	if err != nil || got.Stdout != "*\n" {
		t.Errorf("a glob was expanded: %q %v", got.Stdout, err)
	}
	got, err = Run([]string{"/bin/echo", "$HOME", "~"}, 5*second)
	if err != nil || got.Stdout != "$HOME ~\n" {
		t.Errorf("a variable or tilde was expanded: %q %v", got.Stdout, err)
	}
}

func TestRunKillsAProgramAtTheTimeout(t *testing.T) {
	start := time.Now()
	got, err := Run([]string{"/bin/sleep", "30"}, 150*time.Millisecond)
	if !errors.Is(err, ErrTimeout) || got != (Result{}) {
		t.Errorf("got %+v err %v", got, err)
	}
	if elapsed := time.Since(start); elapsed > 10*second {
		t.Errorf("the program was not killed at the timeout: %v", elapsed)
	}
}

func TestRunDoesNotReportATimeoutForAFastProgram(t *testing.T) {
	if _, err := Run([]string{"/usr/bin/true"}, 5*second); err != nil {
		t.Error(err)
	}
}

func TestRunReportsAProgramThatCannotStart(t *testing.T) {
	_, err := Run([]string{"/no/such/program"}, 5*second)
	if err == nil || errors.Is(err, ErrTimeout) || !strings.Contains(err.Error(), "/no/such/program") {
		t.Errorf("err %v", err)
	}
	if _, err := Run([]string{"/etc/hosts"}, 5*second); err == nil {
		t.Error("a file that is not executable was started")
	}
}

func TestRunReadsNoStandardInput(t *testing.T) {
	got, err := Run([]string{"/bin/cat"}, 5*second)
	if err != nil || got.Stdout != "" {
		t.Errorf("cat read something: %q %v", got.Stdout, err)
	}
}

func TestRunEnvUsesExactlyTheGivenEnvironment(t *testing.T) {
	t.Setenv("ZASLON_PROC_TEST_SECRET", "leak")
	got, err := RunEnv([]string{"/usr/bin/env"}, 5*second, []string{"ONLY=this"}, "")
	if err != nil || got.Stdout != "ONLY=this\n" {
		t.Errorf("the environment was not cleaned: %q %v", got.Stdout, err)
	}
	got, err = RunEnv([]string{"/usr/bin/env"}, 5*second, []string{}, "")
	if err != nil || strings.Contains(got.Stdout, "ZASLON_PROC_TEST_SECRET") {
		t.Errorf("an empty environment still passed variables: %q %v", got.Stdout, err)
	}
}

func TestRunEnvWithNilKeepsTheCallersEnvironment(t *testing.T) {
	t.Setenv("ZASLON_PROC_TEST_VISIBLE", "yes")
	got, err := RunEnv([]string{"/usr/bin/env"}, 5*second, nil, "")
	if err != nil || !strings.Contains(got.Stdout, "ZASLON_PROC_TEST_VISIBLE=yes") {
		t.Errorf("%q %v", got.Stdout, err)
	}
}

func TestRunEnvPassesStandardInput(t *testing.T) {
	got, err := RunEnv([]string{"/bin/cat"}, 5*second, []string{}, "line one\nline two")
	if err != nil || got.Stdout != "line one\nline two" {
		t.Errorf("%q %v", got.Stdout, err)
	}
}

func TestRunEnvTimesOutWhileWaitingForInput(t *testing.T) {
	_, err := RunEnv([]string{"/bin/sleep", "30"}, 150*time.Millisecond, []string{}, "x")
	if !errors.Is(err, ErrTimeout) {
		t.Errorf("err %v", err)
	}
}

func TestRunIsARunner(t *testing.T) {
	var r Runner = Run
	if got, err := r([]string{"/bin/echo", "x"}, 5*second); err != nil || got.Stdout != "x\n" {
		t.Errorf("%+v %v", got, err)
	}
}

func TestTheToolPathsAreTheSystemOnes(t *testing.T) {
	if Osascript != "/usr/bin/osascript" || Afplay != "/usr/bin/afplay" {
		t.Errorf("%s %s", Osascript, Afplay)
	}
}
