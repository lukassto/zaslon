package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/lukassto/zaslon/internal/steps/stepstest"
)

// rich turns the harness into a colour terminal.
func (h *harness) rich() {
	h.vars["TERM"] = "xterm-256color"
	h.env.Platform.StdoutTTY = true
}

// screen is what a person sees of the last run, with the home directory
// replaced so that a dump does not depend on the temporary folder.
func (h *harness) screen() string {
	s := stepstest.Screen(h.out.String())
	return strings.NewReplacer(h.root, "<tmp>").Replace(s)
}

func skipUnlessPOSIX(t *testing.T) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the harness fakes a Linux platform, whose mode bit checks fail on NTFS")
	}
}

func TestInitStepLines(t *testing.T) {
	t.Parallel()
	skipUnlessPOSIX(t)
	h := newHarness(t)
	h.rich()
	writeReal(t, h.userSettings(), `{"theme":"dark"}`+"\n")
	if code := h.run("init", "--yes"); code != 0 {
		t.Fatalf("exit %d: %s", code, h.errb)
	}
	out := h.out.String()
	if !strings.HasPrefix(out, "\n  ▀▀▀▀█") && !strings.Contains(out, "▀▀▀▀█") {
		t.Errorf("no Z mark:\n%s", out)
	}
	if !strings.HasSuffix(out, "\n\n") || !strings.Contains(out, "\x1b[?25l") || !strings.Contains(out, "\x1b[?25h") {
		t.Errorf("cursor not hidden and restored, or no closing blank line: %q", out[max(0, len(out)-60):])
	}
	scr := h.screen()
	for _, want := range []string{
		"zaslon dev · set up", "user scope · ~/.claude/settings.json",
		"✓ Backed up", "✓ Hooks added  ~/.claude/settings.json", "Check the setup with zaslon doctor",
	} {
		if !strings.Contains(scr, want) {
			t.Errorf("screen lacks %q:\n%s", want, scr)
		}
	}
	if strings.Contains(scr, "○") || strings.Contains(scr, "◜") {
		t.Errorf("a step is left open:\n%s", scr)
	}
	dumpLook(t, "init.txt", scr)

	h.run("init", "--yes")
	h.mustContain("second run", h.out.String(), "already has the Zaslon hooks")
	h.mustNotContain("second run", h.out.String(), "▀▀▀▀█")
}

func TestInitPlainHasNoEscapes(t *testing.T) {
	t.Parallel()
	skipUnlessPOSIX(t)
	for name, set := range map[string]func(*harness){
		"not a terminal": func(*harness) {},
		"NO_COLOR":       func(h *harness) { h.rich(); h.vars["NO_COLOR"] = "1" },
		"dumb terminal":  func(h *harness) { h.rich(); h.vars["TERM"] = "dumb" },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			h := newHarness(t)
			set(h)
			if code := h.run("init", "--yes"); code != 0 {
				t.Fatalf("exit %d: %s", code, h.errb)
			}
			out := h.out.String()
			if strings.ContainsRune(out, '\x1b') {
				t.Errorf("escape in plain output: %q", out)
			}
			h.mustContain("stdout", out, "zaslon dev · set up", "[ok]   Hooks added  ~/.claude/settings.json", "Check the setup with zaslon doctor")
			h.mustNotContain("stdout", out, "Backed up")
			dumpLook(t, "init-plain.txt", strings.ReplaceAll(out, h.root, "<tmp>"))
		})
	}
}

func TestInitStepFailureShowsTheCrossAndTheReason(t *testing.T) {
	t.Parallel()
	skipUnlessPOSIX(t)
	h := newHarness(t)
	h.rich()
	dir := filepath.Dir(h.userSettings())
	if err := os.MkdirAll(dir, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o700) })
	if f, err := os.Create(filepath.Join(dir, "probe")); err == nil { // a process that ignores the mode, such as root
		_ = f.Close()
		t.Skip("the file system does not enforce the mode")
	}
	if code := h.run("init", "--yes"); code != ExitFail {
		t.Fatalf("exit %d", code)
	}
	scr := h.screen()
	if !strings.Contains(scr, "✗ Add hooks") || !strings.Contains(scr, "failed") || strings.Contains(scr, "✓") {
		t.Errorf("failure not shown:\n%s", scr)
	}
	if h.errb.Len() == 0 {
		t.Error("the reason did not reach stderr")
	}
	if !strings.HasSuffix(h.out.String(), "\x1b[?25h") && !strings.Contains(h.out.String(), "\x1b[?25h") {
		t.Error("the cursor was not restored")
	}
}

func TestUninstallStepLines(t *testing.T) {
	t.Parallel()
	skipUnlessPOSIX(t)
	h := newHarness(t)
	h.run("init", "--yes")
	h.rich()
	if code := h.run("uninstall", "--yes"); code != 0 {
		t.Fatalf("exit %d: %s", code, h.errb)
	}
	scr := h.screen()
	for _, want := range []string{
		"zaslon dev · uninstall", "✓ Backed up", "✓ Hooks removed ~/.claude/settings.json", "No Zaslon hooks left in ~/.claude/settings.json",
	} {
		if !strings.Contains(scr, want) {
			t.Errorf("screen lacks %q:\n%s", want, scr)
		}
	}
	dumpLook(t, "uninstall.txt", scr)

	h.vars["TERM"] = "dumb"
	h.run("init", "--yes")
	h.run("uninstall", "--yes")
	h.mustContain("plain", h.out.String(), "[ok]   Hooks removed ~/.claude/settings.json", "No Zaslon hooks left in ~/.claude/settings.json")
	h.mustNotContain("plain", h.out.String(), "\x1b")
	dumpLook(t, "uninstall-plain.txt", strings.ReplaceAll(h.out.String(), h.root, "<tmp>"))
}

func TestDryRunShowsNoSteps(t *testing.T) {
	t.Parallel()
	skipUnlessPOSIX(t)
	h := newHarness(t)
	h.rich()
	if code := h.run("init", "--dry-run"); code != 0 {
		t.Fatal(code)
	}
	h.mustContain("stdout", h.out.String(), "Dry run")
	h.mustNotContain("stdout", h.out.String(), "Hooks added", "\x1b[?25l")
	if fileExists(h.userSettings()) {
		t.Error("dry run wrote the settings file")
	}
}

func TestDoctorStepLines(t *testing.T) {
	t.Parallel()
	skipUnlessPOSIX(t)
	h := newHarness(t)
	h.run("init", "--yes")
	h.env.Platform.StdoutTTY = false
	if code := h.run("doctor", "--json"); code > 2 {
		t.Fatal(code)
	}
	jsonPlain := h.out.String()
	plainCode := h.run("doctor")

	h.rich()
	code := h.run("doctor")
	if code != plainCode {
		t.Errorf("exit %d on a colour terminal, %d plain", code, plainCode)
	}
	scr := h.screen()
	for _, want := range []string{"zaslon dev · doctor", " checks", "✓ Policy loads", "25 ok"} {
		if !strings.Contains(scr, want) {
			t.Errorf("screen lacks %q:\n%s", want, scr)
		}
	}
	if strings.Contains(h.out.String(), "[ ok ]") {
		t.Error("plain badge on a colour terminal")
	}
	dumpLook(t, "doctor.txt", scr)

	h.run("doctor", "--json")
	if h.out.String() != jsonPlain {
		t.Errorf("--json differs on a colour terminal:\n%s\n%s", h.out, jsonPlain)
	}
	var rep struct{ ExitCode int }
	if err := json.Unmarshal(h.out.Bytes(), &rep); err != nil || strings.ContainsRune(h.out.String(), '\x1b') {
		t.Errorf("json broken: %v", err)
	}
	h.env.Platform.StdoutTTY = false
	h.run("doctor")
	dumpLook(t, "doctor-plain.txt", strings.ReplaceAll(h.out.String(), h.root, "<tmp>"))
}

func TestDoctorStepLinesShowHintOnlyForProblems(t *testing.T) {
	t.Parallel()
	skipUnlessPOSIX(t)
	h := newHarness(t)
	h.rich()
	if code := h.run("doctor"); code != 2 {
		t.Fatalf("exit %d, want 2 without a registered hook", code)
	}
	scr := h.screen()
	if !strings.Contains(scr, "✗ Hook registered for PreToolUse") || !strings.Contains(scr, "Run `zaslon init`") {
		t.Errorf("failure and hint missing:\n%s", scr)
	}
	for _, l := range strings.Split(scr, "\n") {
		if strings.HasPrefix(strings.TrimSpace(l), "✓") && strings.Contains(l, "fix:") {
			t.Errorf("an ok line has a hint: %q", l)
		}
	}
}

func TestInitSkillIsAStepAndTheHintComesLast(t *testing.T) {
	t.Parallel()
	skipUnlessPOSIX(t)
	h := newHarness(t)
	h.env.Skills = fstest.MapFS{"zaslon-learn/SKILL.md": {Data: []byte("---\nname: zaslon-learn\n---\n")}}
	h.rich()
	if code := h.run("init", "--yes", "--skill"); code != 0 {
		t.Fatalf("exit %d: %s", code, h.errb)
	}
	scr := h.screen()
	hooks, skill, hint := strings.Index(scr, "✓ Hooks added"), strings.Index(scr, "✓ Skill added"), strings.Index(scr, "Check the setup")
	if hooks < 0 || skill < hooks || hint < skill || strings.Count(scr, "Check the setup") != 1 {
		t.Errorf("order of hooks, skill and hint wrong:\n%s", scr)
	}
}

// dumpLook writes a screen for review when SETUP_LOOK_DIR names a folder. The
// variable does not start with the prefix of the product variables.
func dumpLook(t *testing.T, name, screen string) {
	t.Helper()
	if dir, ok := os.LookupEnv("SETUP_LOOK_DIR"); ok && dir != "" {
		if err := stepstest.Dump(dir, name, screen); err != nil {
			t.Fatal(err)
		}
	}
}

func TestInitRichShowsASummaryNotTheDiff(t *testing.T) {
	t.Parallel()
	skipUnlessPOSIX(t)
	h := newHarness(t)
	h.rich()
	h.env.Platform.StdinTTY = true
	h.stdin("y\n")
	if code := h.run("init"); code != 0 {
		t.Fatalf("exit %d: %s", code, h.errb)
	}
	scr := h.screen()
	for _, want := range []string{
		"adds 3 hooks to ~/.claude/settings.json", "PreToolUse", "<tmp>/bin/zaslon hook pre", "PostToolUse", "zaslon hook post",
		"UserPromptSubmit", "zaslon hook prompt", "! The agent can edit this file", "Add the hooks? [y/N]", "✓ Hooks added",
	} {
		if !strings.Contains(scr, want) {
			t.Errorf("screen lacks %q:\n%s", want, scr)
		}
	}
	if strings.Contains(scr, "@@") || strings.Contains(scr, "+++") || strings.Contains(scr, "Changes to") {
		t.Errorf("the diff is shown:\n%s", scr)
	}
	if !fileExists(h.userSettings()) {
		t.Error("a yes did not write")
	}

	h = newHarness(t)
	h.rich()
	h.env.Platform.StdinTTY = true
	h.stdin("n\n")
	if code := h.run("init"); code != ExitFail || fileExists(h.userSettings()) {
		t.Errorf("a no wrote or did not fail: %d", code)
	}

	h = newHarness(t)
	h.rich()
	if code := h.run("init", "--diff", "--dry-run"); code != 0 {
		t.Fatal(code)
	}
	h.mustContain("stdout", h.out.String(), "+++", "Dry run")
}

func TestUninstallRichListsTheRemovedCommands(t *testing.T) {
	t.Parallel()
	skipUnlessPOSIX(t)
	h := newHarness(t)
	h.run("init", "--yes")
	h.rich()
	if code := h.run("uninstall", "--dry-run"); code != 0 {
		t.Fatal(code)
	}
	scr := h.screen()
	for _, want := range []string{"removes 3 hooks from ~/.claude/settings.json", "<tmp>/bin/zaslon hook pre", "zaslon hook prompt", "Dry run"} {
		if !strings.Contains(scr, want) {
			t.Errorf("screen lacks %q:\n%s", want, scr)
		}
	}
	if strings.Contains(scr, "@@") || len(strings.Split(scr, "\n")) > 20 {
		t.Errorf("not compact:\n%s", scr)
	}
	dumpLook(t, "uninstall-dryrun.txt", scr)
}
