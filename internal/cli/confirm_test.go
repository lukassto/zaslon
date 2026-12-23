package cli

import (
	"io"
	"runtime"
	"strings"
	"testing"
)

// Every command that weakens protection asks on the terminal, and neither a
// flag nor stdin answers for the person.
func TestWeakeningCommandsNeedTheTerminal(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" {
		t.Skip("the harness fakes a POSIX host (slash paths, mode bits, GOOS linux)")
	}
	answers := map[string]func(*harness){
		"no terminal": func(h *harness) { h.env.Tty = nil },
		"person says no": func(h *harness) {
			h.env.Tty = func() (io.ReadCloser, error) { return io.NopCloser(strings.NewReader("n\n")), nil }
		},
	}
	commands := map[string][]string{
		"config set":                   {"config", "set", "preset", "strict"},
		"config set own written files": {"config", "set", "taint.own_written_files", "true"},
		"trust":                        {"trust", ".zaslon/policy.yml"},
		"update":                       {"update", "--yes"},
		"uninstall":                    {"uninstall", "--yes"},
		"taint clear":                  {"taint", "clear", "--all", "--yes"},
		"canary plant":                 {"canary", "plant", "--yes", "--kind", "api-key"},
	}
	for cmd, args := range commands {
		for name, setup := range answers {
			t.Run(cmd+" "+name, func(t *testing.T) {
				h := newHarness(t)
				h.fs.files[h.env.Platform.Cwd+"/.zaslon/policy.yml"] = []byte("rules: []\n")
				if cmd == "uninstall" {
					h.run("init", "--yes")
				}
				setup(h)
				h.stdin("y\n")
				h.env.Platform.StdinTTY = true
				if code := h.run(args...); code != ExitFail {
					t.Fatalf("exit %d, want %d: %s", code, ExitFail, h.errb)
				}
				h.mustContain("stderr", h.errb.String(), "zaslon: ")
				if cmd == "config set" && h.fs.writes != 0 {
					t.Error("the config was written")
				}
			})
		}
	}
}

func TestUpdateCheckNeedsNoConfirmation(t *testing.T) {
	t.Parallel()
	for _, args := range [][]string{{"update", "--check"}, {"update", "--dry-run"}, {"update", "--help"}} {
		if changesBinary(args[1:]) {
			t.Errorf("%v counts as a change", args)
		}
	}
	if !changesBinary([]string{"--yes"}) || !changesBinary(nil) {
		t.Error("an install is not counted as a change")
	}
}
