package cli

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func (h *harness) userSettings() string {
	return filepath.Join(h.env.Platform.Home, ".claude", "settings.json")
}

func TestInitDryRunWritesNothing(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" {
		t.Skip("the harness fakes a Linux platform, whose mode bit checks fail on NTFS")
	}
	h := newHarness(t)
	if code := h.run("init", "--dry-run"); code != 0 {
		t.Fatalf("exit %d: %s", code, h.errb)
	}
	h.mustContain("stdout", h.out.String(), "+++", `"PreToolUse"`, "hook pre", "Dry run", `"matcher": "*"`)
	if fileExists(h.userSettings()) {
		t.Error("dry run wrote the settings file")
	}
}

func TestInitRefusesWithoutTerminalAndYes(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" {
		t.Skip("the harness fakes a Linux platform, whose mode bit checks fail on NTFS")
	}
	h := newHarness(t)
	if code := h.run("init"); code != 1 {
		t.Fatalf("exit %d", code)
	}
	h.mustContain("stderr", h.errb.String(), "not a terminal", "--yes")
	if fileExists(h.userSettings()) {
		t.Error("the file was written without confirmation")
	}
}

func TestInitYesWritesAndBacksUp(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" {
		t.Skip("the harness fakes a Linux platform, whose mode bit checks fail on NTFS")
	}
	h := newHarness(t)
	writeReal(t, h.userSettings(), `{"theme":"dark"}`+"\n")
	if code := h.run("init", "--yes"); code != 0 {
		t.Fatalf("exit %d: %s", code, h.errb)
	}
	got := readFile(t, h.userSettings())
	h.mustContain("settings", got, `"theme"`, h.env.Platform.Binary+" hook pre", `"onFailure":"block"`)
	h.mustContain("stdout", h.out.String(), "Backed up", "Hooks added", "~/.claude/settings.json", "zaslon doctor")
	entries, _ := filepath.Glob(h.userSettings() + ".zaslon-backup-*")
	if len(entries) != 1 {
		t.Errorf("backups = %v", entries)
	}
	// A second run changes nothing.
	if code := h.run("init", "--yes"); code != 0 {
		t.Fatal(code)
	}
	h.mustContain("stdout", h.out.String(), "already has the Zaslon hooks")
}

func TestInitConfigMapsToSettings(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" {
		t.Skip("the harness fakes a Linux platform, whose mode bit checks fail on NTFS")
	}
	h := newHarness(t)
	h.vars["ZASLON_HOST_MATCHER"] = "^(Bash)$"
	h.vars["ZASLON_HOST_ON_FAILURE_BLOCK"] = "false"
	h.vars["ZASLON_HOST_TIMEOUT_SECONDS"] = "7"
	if code := h.run("init", "--yes"); code != 0 {
		t.Fatalf("exit %d: %s", code, h.errb)
	}
	got := readFile(t, h.userSettings())
	h.mustContain("settings", got, `"^(Bash)$"`, `"timeout": 7`)
	h.mustNotContain("settings", got, "onFailure")
}

func TestInitConfirmation(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" {
		t.Skip("the harness fakes a Linux platform, whose mode bit checks fail on NTFS")
	}
	for _, tt := range []struct {
		answer  string
		written bool
		code    int
	}{{"y\n", true, 0}, {"YES\n", true, 0}, {"n\n", false, 1}, {"\n", false, 1}, {"", false, 1}} {
		t.Run(strings.TrimSpace(tt.answer), func(t *testing.T) {
			t.Parallel()
			h := newHarness(t)
			h.env.Platform.StdinTTY = true
			h.stdin(tt.answer)
			if code := h.run("init"); code != tt.code {
				t.Fatalf("exit %d", code)
			}
			if fileExists(h.userSettings()) != tt.written {
				t.Errorf("written = %v", !tt.written)
			}
			h.mustContain("stdout", h.out.String(), "[y/N]")
		})
	}
}

func TestInitScopes(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" {
		t.Skip("the harness fakes a Linux platform, whose mode bit checks fail on NTFS")
	}
	h := newHarness(t)
	for scope, want := range map[string]string{
		"project": filepath.Join(h.env.Platform.Cwd, ".claude", "settings.json"),
		"local":   filepath.Join(h.env.Platform.Cwd, ".claude", "settings.local.json"),
	} {
		if code := h.run("init", "--scope", scope, "--yes"); code != 0 {
			t.Fatalf("%s: exit %d: %s", scope, code, h.errb)
		}
		if !fileExists(want) {
			t.Errorf("%s: %s not written", scope, want)
		}
	}
	h.vars["CLAUDE_CONFIG_DIR"] = filepath.Join(h.root, "alt")
	if code := h.run("init", "--yes"); code != 0 || !fileExists(filepath.Join(h.root, "alt", "settings.json")) {
		t.Errorf("CLAUDE_CONFIG_DIR ignored: %d %s", code, h.errb)
	}
}

func TestInitRejects(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	if code := h.run("init", "--scope", "galaxy"); code != 2 {
		t.Errorf("unknown scope: %d", code)
	}
	if code := h.run("init", "extra"); code != 2 {
		t.Errorf("extra arg: %d", code)
	}
	if code := h.run("init", "--binary", "relative/zaslon", "--yes"); code != 1 {
		t.Errorf("relative binary: %d", code)
	}
	h.mustContain("stderr", h.errb.String(), "not an absolute path")
	inside := filepath.Join(h.env.Platform.Cwd, "zaslon")
	writeReal(t, inside, "x")
	if err := os.Chmod(inside, 0o755); err != nil {
		t.Fatal(err)
	}
	if code := h.run("init", "--binary", inside, "--yes"); code != 1 {
		t.Errorf("binary inside the project: %d", code)
	}
	h.setConfig("preset: nope\n")
	if code := h.run("init", "--yes"); code != 1 {
		t.Errorf("broken config: %d", code)
	}
	writeReal(t, h.userSettings(), "{not json")
	h.setConfig("")
	if code := h.run("init", "--yes"); code != 1 {
		t.Errorf("broken settings: %d", code)
	}
}

func TestUninstall(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" {
		t.Skip("the harness fakes a Linux platform, whose mode bit checks fail on NTFS")
	}
	h := newHarness(t)
	if code := h.run("uninstall", "--yes"); code != 0 {
		t.Fatal(code)
	}
	h.mustContain("stdout", h.out.String(), "no Zaslon hooks")
	if code := h.run("init", "--yes"); code != 0 {
		t.Fatal(code)
	}
	tty := h.env.Tty
	h.env.Tty = nil
	for _, args := range [][]string{{"uninstall"}, {"uninstall", "--yes"}} {
		if code := h.run(args...); code != 1 {
			t.Errorf("%v without a terminal: %d", args, code)
		}
	}
	h.env.Tty = tty
	if code := h.run("uninstall", "--dry-run"); code != 0 {
		t.Fatal(code)
	}
	if !strings.Contains(readFile(t, h.userSettings()), "hook pre") {
		t.Error("dry run removed the hooks")
	}
	if code := h.run("uninstall", "--yes"); code != 0 {
		t.Fatalf("%d %s", code, h.errb)
	}
	h.mustContain("stdout", h.out.String(), "Hooks removed", "No Zaslon hooks left")
	if strings.Contains(readFile(t, h.userSettings()), "hook pre") {
		t.Error("hooks are still there")
	}
	if code := h.run("uninstall", "--scope", "managed"); code != 0 {
		t.Errorf("managed without a file: %d", code)
	}
	h.mustContain("stdout", h.out.String(), "no Zaslon hooks")
	if code := h.run("uninstall", "x"); code != 2 {
		t.Errorf("extra arg: %d", code)
	}
}

func TestApplyWriteFailureIsReported(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	blocker := filepath.Join(h.root, "blocker")
	writeReal(t, blocker, "x")
	h.vars["CLAUDE_CONFIG_DIR"] = filepath.Join(blocker, "sub")
	if code := h.run("init", "--yes"); code != 1 {
		t.Errorf("exit %d", code)
	}
}
