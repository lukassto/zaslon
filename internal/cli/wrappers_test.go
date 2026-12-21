package cli

import (
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/lukassto/zaslon/internal/app"
)

const wrappersTable = "wrappers:\n  launch:\n    subcommand: run\n    separator: true\n"

// captureWrappers records the wrapper table that the engine factory receives.
func captureWrappers(h *harness) *[]byte {
	var got []byte
	h.env.Engine = func(in EngineInput) (app.Judge, error) {
		got = in.Wrappers
		return h.judge, nil
	}
	return &got
}

func TestHookPassesTheDefaultWrappersFile(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" {
		t.Skip("the harness fakes a POSIX host (slash paths, mode bits, GOOS linux)")
	}
	h := newHarness(t)
	got := captureWrappers(h)
	h.fs.files[filepath.Join(h.env.Platform.ConfigDir, "zaslon", "wrappers.yml")] = []byte(wrappersTable)
	h.stdin(pre("ls"))
	h.run("hook", "pre")
	if string(*got) != wrappersTable {
		t.Errorf("the engine got %q, want the default wrappers file", *got)
	}
}

func TestHookWithoutWrappersFileHasNoTable(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" {
		t.Skip("the harness fakes a POSIX host (slash paths, mode bits, GOOS linux)")
	}
	h := newHarness(t)
	got := captureWrappers(h)
	h.stdin(pre("ls"))
	h.run("hook", "pre")
	if *got != nil {
		t.Errorf("the engine got %q, want no table", *got)
	}
	if strings.Contains(h.out.String(), `"ask"`) {
		t.Errorf("a missing default wrappers file must not make the hook ask: %s", h.out.String())
	}
}

func TestHookAsksWhenTheNamedWrappersFileIsMissing(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" {
		t.Skip("the harness fakes a POSIX host (slash paths, mode bits, GOOS linux)")
	}
	h := newHarness(t)
	missing := filepath.Join(h.root, "nowhere", "wrappers.yml")
	h.setConfig("shell:\n  wrappers_file: " + missing + "\n")
	h.stdin(pre("ls"))
	h.run("hook", "pre")
	if dec, _ := permission(t, h.out.String()); dec != "ask" {
		t.Errorf("decision %q, want ask", dec)
	}
	h.mustContain("stderr", h.errb.String(), "wrappers file")
}

func TestHookUsesTheNamedWrappersFile(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" {
		t.Skip("the harness fakes a POSIX host (slash paths, mode bits, GOOS linux)")
	}
	h := newHarness(t)
	got := captureWrappers(h)
	path := filepath.Join(h.root, "mine", "wrappers.yml")
	h.fs.files[path] = []byte(wrappersTable)
	h.setConfig("shell:\n  wrappers_file: " + path + "\n")
	h.stdin(pre("ls"))
	h.run("hook", "pre")
	if !strings.Contains(string(*got), "launch") {
		t.Errorf("the engine got %q", *got)
	}
}

func TestWrappersFileMustBeAbsolute(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	if code := h.run("config", "set", "shell.wrappers_file", "relative.yml"); code == 0 {
		t.Error("a relative path was accepted")
	}
}
