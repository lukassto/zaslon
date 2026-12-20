//go:build !windows

package notifier

import (
	"encoding/base64"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/lukassto/zaslon/internal/popup/proc"
)

// fake records every call. When it sees osacompile it creates the bundle files the
// real tool would, so the steps after it have something to work on.
type fake struct {
	calls [][]string
	fail  string // base name of the tool that exits 1
	err   error
}

func (f *fake) run(args []string, _ time.Duration) (proc.Result, error) {
	f.calls = append(f.calls, args)
	if f.err != nil {
		return proc.Result{}, f.err
	}
	if filepath.Base(args[0]) == f.fail {
		return proc.Result{Code: 1, Stderr: "boom\n"}, nil
	}
	if args[0] == Osacompile {
		app := args[2]
		_ = os.MkdirAll(filepath.Join(app, "Contents", "MacOS"), 0o750)
		_ = os.MkdirAll(filepath.Join(app, "Contents", "Resources"), 0o750)
		_ = os.WriteFile(filepath.Join(app, "Contents", "MacOS", "applet"), []byte("x"), 0o700)
		_ = os.WriteFile(filepath.Join(app, "Contents", "Resources", "Assets.car"), []byte("x"), 0o600)
		_ = os.WriteFile(filepath.Join(app, "Contents", "Info.plist"), []byte("<string>"+BundleID+"</string>"), 0o600)
	}
	return proc.Result{}, nil
}

func TestEmbeddedFiles(t *testing.T) {
	if len(Icon) < 1000 || string(Icon[:4]) != "icns" {
		t.Errorf("icon is not an icns file (%d bytes)", len(Icon))
	}
	if !strings.Contains(string(Script), "display notification") {
		t.Error("script does not post a notification")
	}
}

func TestInstallRunsTheBuildStepsInOrder(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "Applications", AppName)
	f := &fake{}
	if err := Install(f.run, dir); err != nil {
		t.Fatal(err)
	}
	tools := make([]string, 0, len(f.calls))
	for _, c := range f.calls {
		tools = append(tools, filepath.Base(c[0])+" "+c[1])
	}
	want := "osacompile -o|plutil -insert|plutil -replace|plutil -insert|plutil -remove|codesign --force|codesign --verify"
	if got := strings.Join(tools, "|"); got != want {
		t.Errorf("steps\n got %s\nwant %s", got, want)
	}
	if !Installed(dir) {
		t.Fatal("helper is not installed after Install")
	}
	if _, err := os.Stat(filepath.Join(dir, "Contents", "Resources", "Assets.car")); err == nil {
		t.Error("asset catalog was kept and would hide the icon")
	}
	icon, _ := os.ReadFile(filepath.Join(dir, "Contents", "Resources", "applet.icns"))
	if string(icon) != string(Icon) {
		t.Error("applet.icns is not the Zaslon icon")
	}
	left, _ := filepath.Glob(filepath.Join(filepath.Dir(dir), ".zaslon-notifier-*"))
	if len(left) != 0 {
		t.Errorf("staging folder left behind: %v", left)
	}
}

func TestInstallFailureKeepsTheOldHelper(t *testing.T) {
	dir := filepath.Join(t.TempDir(), AppName)
	if err := Install((&fake{}).run, dir); err != nil {
		t.Fatal(err)
	}
	for _, tool := range []string{"osacompile", "plutil", "codesign"} {
		if err := Install((&fake{fail: tool}).run, dir); err == nil || !strings.Contains(err.Error(), tool) {
			t.Errorf("%s failure: err %v", tool, err)
		}
		if !Installed(dir) {
			t.Fatalf("%s failure removed the working helper", tool)
		}
	}
	if err := Install((&fake{err: errors.New("no tool")}).run, dir); err == nil {
		t.Error("a start error was swallowed")
	}
}

func TestInstallAndRemoveRefuseForeignApps(t *testing.T) {
	dir := filepath.Join(t.TempDir(), AppName)
	foreign := filepath.Join(dir, "Contents", "Info.plist")
	if err := os.MkdirAll(filepath.Dir(foreign), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(foreign, []byte("<string>com.example.other</string>"), 0o600); err != nil {
		t.Fatal(err)
	}
	f := &fake{}
	if err := Install(f.run, dir); err == nil || len(f.calls) != 0 {
		t.Errorf("Install touched a foreign app: err %v calls %d", err, len(f.calls))
	}
	if removed, err := Remove(dir); err == nil || removed {
		t.Errorf("Remove deleted a foreign app: %v %v", removed, err)
	}
	if _, err := os.Stat(foreign); err != nil {
		t.Error("foreign app was changed")
	}
}

func TestRemove(t *testing.T) {
	dir := filepath.Join(t.TempDir(), AppName)
	if removed, err := Remove(dir); removed || err != nil {
		t.Errorf("absent: %v %v", removed, err)
	}
	if err := Install((&fake{}).run, dir); err != nil {
		t.Fatal(err)
	}
	if removed, err := Remove(dir); !removed || err != nil || Installed(dir) {
		t.Errorf("present: %v %v", removed, err)
	}
}

func TestShowPassesTextEncodedAndFallsBackWhenNotInstalled(t *testing.T) {
	dir := filepath.Join(t.TempDir(), AppName)
	f := &fake{}
	if err := Show(f.run, dir, "Zaslon", "x"); !errors.Is(err, ErrNotInstalled) || len(f.calls) != 0 {
		t.Fatalf("not installed: err %v calls %d", err, len(f.calls))
	}
	if err := Install(f.run, dir); err != nil {
		t.Fatal(err)
	}
	f.calls = nil
	body := "Grüße \"q\" $(id) ; ✓"
	if err := Show(f.run, dir, "Zaslon", body); err != nil {
		t.Fatal(err)
	}
	got := f.calls[0]
	if got[0] != Open || got[1] != "-n" || got[3] != dir {
		t.Fatalf("unexpected open call %v", got)
	}
	dec, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(got[7], "ZASLON_BODY="))
	if err != nil || string(dec) != body {
		t.Errorf("body did not round trip: %q %v", dec, err)
	}
	if strings.Contains(strings.Join(got, " "), "$(id)") {
		t.Error("text reached the command line unencoded")
	}
	if err := Show((&fake{fail: "open"}).run, dir, "t", "b"); err == nil {
		t.Error("a failing open reported success")
	}
}

// The real build needs the macOS tools; it is the only test that proves the plist
// edits and the ad hoc signature hold together.
func TestInstallBuildsASignedBundleOnMacOS(t *testing.T) {
	if runtime.GOOS != "darwin" || !isFile(Osacompile) || !isFile(Codesign) || !isFile(Plutil) {
		t.Skip("needs the macOS osacompile, plutil and codesign")
	}
	dir := filepath.Join(t.TempDir(), AppName)
	if err := Install(proc.Run, dir); err != nil {
		t.Fatal(err)
	}
	if !Installed(dir) {
		t.Fatal("not installed")
	}
	out, err := proc.Run([]string{Codesign, "-dv", dir}, 10*time.Second)
	if err != nil || !strings.Contains(out.Stderr, "Identifier="+BundleID) {
		t.Errorf("signature does not carry the bundle id: %v\n%s", err, out.Stderr)
	}
	plist, _ := os.ReadFile(filepath.Join(dir, "Contents", "Info.plist"))
	if !strings.Contains(string(plist), "LSUIElement") || strings.Contains(string(plist), "CFBundleIconName") {
		t.Error("Info.plist lacks LSUIElement or still names an icon asset")
	}
}
