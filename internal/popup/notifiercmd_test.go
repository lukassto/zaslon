//go:build !windows

package popup

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/lukassto/zaslon/internal/popup/notifier"
	"github.com/lukassto/zaslon/internal/popup/proc"
	"github.com/lukassto/zaslon/internal/steps"
	"github.com/lukassto/zaslon/internal/steps/stepstest"
)

// bundleMaker stands in for the macOS tools: osacompile creates the bundle files.
func bundleMaker(calls *[]string) proc.Runner {
	return func(args []string, _ time.Duration) (proc.Result, error) {
		*calls = append(*calls, filepath.Base(args[0]))
		if args[0] == notifier.Osacompile {
			plist := filepath.Join(args[2], "Contents", "Info.plist")
			_ = os.MkdirAll(filepath.Join(args[2], "Contents", "MacOS"), 0o750)
			_ = os.MkdirAll(filepath.Join(args[2], "Contents", "Resources"), 0o750)
			_ = os.WriteFile(filepath.Join(args[2], "Contents", "MacOS", "applet"), []byte("x"), 0o700)
			_ = os.WriteFile(plist, []byte("<string>"+notifier.BundleID+"</string>"), 0o600)
		}
		return proc.Result{}, nil
	}
}

func TestNotifierInstallAndRemoveCommands(t *testing.T) {
	r := newRig(t)
	var calls []string
	r.env.Process = bundleMaker(&calls)
	app, _ := New(r.env)
	dir := filepath.Join(r.env.Home, "Applications", notifier.AppName)
	if code := app.Run([]string{"notifier", "install"}); code != ExitOK || !notifier.Installed(dir) {
		t.Fatalf("install: exit %d, installed %v, stderr %q", code, notifier.Installed(dir), r.errs.String())
	}
	if !strings.Contains(r.out.String(), "~/Applications/"+notifier.AppName) {
		t.Errorf("install output = %q", r.out.String())
	}
	r.out.Reset()
	if code := app.Run([]string{"notifier", "remove"}); code != ExitOK || notifier.Installed(dir) {
		t.Errorf("remove: exit %d", code)
	}
	r.out.Reset()
	if code := app.Run([]string{"notifier", "remove"}); code != ExitOK || !strings.Contains(r.out.String(), "nothing to remove") {
		t.Errorf("remove again: exit %d, out %q", code, r.out.String())
	}
	for _, args := range [][]string{{"notifier"}, {"notifier", "nope"}, {"notifier", "install", "x"}} {
		if code := app.Run(args); code != ExitUsage {
			t.Errorf("%v: exit %d", args, code)
		}
	}
}

func TestNotifierInstallFailureExitsOne(t *testing.T) {
	r := newRig(t)
	r.env.Process = func([]string, time.Duration) (proc.Result, error) {
		return proc.Result{Code: 1, Stderr: "no compiler"}, nil
	}
	app, _ := New(r.env)
	if code := app.Run([]string{"notifier", "install"}); code != ExitFailure || !strings.Contains(r.errs.String(), "no compiler") {
		t.Errorf("exit %d, stderr %q", code, r.errs.String())
	}
}

// Without the helper the notification goes through osascript as before; with it,
// through the helper; and a helper that fails costs no notification.
func TestNotificationUsesTheHelperAndFallsBack(t *testing.T) {
	r := newRig(t)
	var calls []string
	r.env.Process = func(args []string, _ time.Duration) (proc.Result, error) {
		calls = append(calls, args[0])
		return proc.Result{}, nil
	}
	r.runner.result = answer("allow_project", 60)
	r.hook("Bash", `{"command":"ls | wc"}`)
	r.hook("Bash", `{"command":"ls"}`)
	if len(calls) != 1 || calls[0] != proc.Osascript {
		t.Fatalf("no helper: calls %v", calls)
	}

	dir := filepath.Join(r.env.Home, "Applications", notifier.AppName)
	if err := notifier.Install(bundleMaker(new([]string)), dir); err != nil {
		t.Fatal(err)
	}
	calls = nil
	r.hook("Bash", `{"command":"ls"}`)
	if len(calls) != 1 || calls[0] != notifier.Open {
		t.Fatalf("helper installed: calls %v", calls)
	}

	r.env.Process = func(args []string, _ time.Duration) (proc.Result, error) {
		calls = append(calls, args[0])
		if args[0] == notifier.Open {
			return proc.Result{Code: 1}, nil
		}
		return proc.Result{}, nil
	}
	calls = nil
	r.hook("Bash", `{"command":"ls"}`)
	if len(calls) != 2 || calls[0] != notifier.Open || calls[1] != proc.Osascript {
		t.Fatalf("helper fails: calls %v", calls)
	}
}

func TestDoctorReportsTheNotifier(t *testing.T) {
	r := newRig(t)
	app, _ := New(r.env)
	app.Run([]string{"doctor"})
	if !strings.Contains(r.out.String(), "notification helper: not installed") {
		t.Errorf("doctor output: %s", r.out.String())
	}
	dir := filepath.Join(r.env.Home, "Applications", notifier.AppName)
	_ = os.MkdirAll(dir, 0o750)
	r.out.Reset()
	app.Run([]string{"doctor"})
	if !strings.Contains(r.out.String(), "FAIL  notification helper") {
		t.Errorf("a foreign folder at the path passed: %s", r.out.String())
	}
}

func TestNotifierStepLines(t *testing.T) {
	r := newRig(t)
	var calls []string
	r.env.Process = bundleMaker(&calls)
	r.env.Version = "1.2.3"
	r.env.Screen = steps.Screen{Rich: true}
	app, _ := New(r.env)
	if code := app.Run([]string{"notifier", "install"}); code != ExitOK {
		t.Fatalf("install: exit %d, stderr %q", code, r.errs.String())
	}
	out := r.out.String()
	scr := strings.ReplaceAll(stepstest.Screen(out), r.env.Home, "<tmp>")
	for _, want := range []string{"zaslon 1.2.3 · notification helper", "~/Applications/Zaslon.app", "✓ Helper built", "The first notification may ask once"} {
		if !strings.Contains(scr, want) {
			t.Errorf("screen lacks %q:\n%s", want, scr)
		}
	}
	if !strings.Contains(out, "\x1b[?25l") || !strings.HasSuffix(strings.TrimRight(out, "\n"), "\x1b[?25h") && !strings.Contains(out, "\x1b[?25h") {
		t.Error("the cursor was not hidden and restored")
	}
	dumpLook(t, "popup.txt", scr)

	r.out.Reset()
	if code := app.Run([]string{"notifier", "remove"}); code != ExitOK {
		t.Fatalf("remove: exit %d", code)
	}
	scr = strings.ReplaceAll(stepstest.Screen(r.out.String()), r.env.Home, "<tmp>")
	if !strings.Contains(scr, "✓ Helper gone") {
		t.Errorf("remove screen:\n%s", scr)
	}
	dumpLook(t, "popup-remove.txt", scr)

	r.env.Screen = steps.Screen{}
	r.out.Reset()
	app, _ = New(r.env)
	app.Run([]string{"notifier", "install"})
	if strings.ContainsRune(r.out.String(), '\x1b') || !strings.Contains(r.out.String(), "[ok]   Helper built") {
		t.Errorf("plain output = %q", r.out.String())
	}
	dumpLook(t, "popup-plain.txt", strings.ReplaceAll(r.out.String(), r.env.Home, "<tmp>"))
}

func TestNotifierInstallFailureShowsTheCross(t *testing.T) {
	r := newRig(t)
	r.env.Process = func([]string, time.Duration) (proc.Result, error) {
		return proc.Result{Code: 1, Stderr: "no compiler"}, nil
	}
	r.env.Screen = steps.Screen{Rich: true}
	app, _ := New(r.env)
	if code := app.Run([]string{"notifier", "install"}); code != ExitFailure {
		t.Fatalf("exit %d", code)
	}
	scr := stepstest.Screen(r.out.String())
	if !strings.Contains(scr, "✗ Build helper") || !strings.Contains(scr, "failed") || !strings.Contains(r.errs.String(), "no compiler") {
		t.Errorf("screen:\n%s\nstderr %q", scr, r.errs.String())
	}
	if !strings.Contains(r.out.String(), "\x1b[?25h") {
		t.Error("the cursor was not restored")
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
