package notifier

import (
	"bytes"
	_ "embed" // the icon and the applet script are compiled into the binary
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/lukassto/zaslon/internal/popup/proc"
)

// Icon is the Zaslon Stack mark on a dark plate as an icns file. It is generated
// from assets/10-stack-black.svg by scripts/notifier_icon.py and committed.
//
//go:embed zaslon.icns
var Icon []byte

// Script is the applet source, see the file for how a notification reaches it.
//
//go:embed notify.applescript
var Script []byte

// Names and tools of the helper. The tools are the ones every macOS ships.
const (
	// BundleID is the identifier notifications of the helper are filed under in System Settings.
	BundleID = "io.github.lukassto.zaslon.notifier"
	// AppName is the folder name of the bundle, also the name Notification Center shows.
	AppName = "Zaslon.app"

	Osacompile = "/usr/bin/osacompile"
	Plutil     = "/usr/bin/plutil"
	Codesign   = "/usr/bin/codesign"
	Open       = "/usr/bin/open"

	// Environment variables the applet reads, and the plist keys used below.
	envTitle = "ZASLON_TITLE"
	envBody  = "ZASLON_BODY"

	buildTimeout = 60 * time.Second
	showTimeout  = 10 * time.Second
)

// ErrNotInstalled says there is no helper bundle of ours at the path.
var ErrNotInstalled = errors.New("notification helper is not installed")

// DefaultDir is where the helper lives: ~/Applications/Zaslon.app.
func DefaultDir(home string) string { return filepath.Join(home, "Applications", AppName) }

// Installed reports whether dir is a helper bundle of ours with its executable.
func Installed(dir string) bool {
	return ours(dir) && isFile(filepath.Join(dir, "Contents", "MacOS", "applet"))
}

func isFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}

// ours reports whether the Info.plist of dir names our bundle identifier. It is
// the guard that keeps Install and Remove away from any other application.
func ours(dir string) bool {
	raw, err := os.ReadFile(filepath.Join(dir, "Contents", "Info.plist")) //nolint:gosec // fixed file below the bundle path
	return err == nil && bytes.Contains(raw, []byte("<string>"+BundleID+"</string>"))
}

// Install builds the helper next to dir and moves it into place, so a failure
// leaves an existing helper untouched. It refuses to replace an application that
// is not ours.
func Install(run proc.Runner, dir string) error {
	parent := filepath.Dir(dir)
	if err := os.MkdirAll(parent, 0o750); err != nil {
		return fmt.Errorf("create %s: %w", parent, err)
	}
	if _, err := os.Lstat(dir); err == nil && !ours(dir) {
		return fmt.Errorf("%s exists and is not the Zaslon notification helper", dir)
	}
	stage, err := os.MkdirTemp(parent, ".zaslon-notifier-")
	if err != nil {
		return fmt.Errorf("create staging folder: %w", err)
	}
	defer func() { _ = os.RemoveAll(stage) }()
	app := filepath.Join(stage, AppName)
	if err := build(run, stage, app); err != nil {
		return err
	}
	if err := os.RemoveAll(dir); err != nil {
		return fmt.Errorf("replace %s: %w", dir, err)
	}
	if err := os.Rename(app, dir); err != nil {
		return fmt.Errorf("move helper into place: %w", err)
	}
	return nil
}

func build(run proc.Runner, stage, app string) error {
	src := filepath.Join(stage, "notify.applescript")
	if err := os.WriteFile(src, Script, 0o600); err != nil {
		return fmt.Errorf("write script: %w", err)
	}
	plist := filepath.Join(app, "Contents", "Info.plist")
	res := filepath.Join(app, "Contents", "Resources")
	steps := [][]string{{Osacompile, "-o", app, src}}
	if err := runAll(run, steps); err != nil {
		return err
	}
	// The applet ships an asset catalog that wins over applet.icns, so it goes.
	if err := os.Remove(filepath.Join(res, "Assets.car")); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("remove asset catalog: %w", err)
	}
	if err := os.WriteFile(filepath.Join(res, "applet.icns"), Icon, 0o600); err != nil {
		return fmt.Errorf("write icon: %w", err)
	}
	return runAll(run, [][]string{
		{Plutil, "-insert", "CFBundleIdentifier", "-string", BundleID, plist},
		{Plutil, "-replace", "CFBundleName", "-string", strings.TrimSuffix(AppName, ".app"), plist},
		{Plutil, "-insert", "LSUIElement", "-bool", "true", plist},
		{Plutil, "-remove", "CFBundleIconName", plist},
		{Codesign, "--force", "--sign", "-", app},
		{Codesign, "--verify", "--strict", app},
	})
}

func runAll(run proc.Runner, steps [][]string) error {
	for _, args := range steps {
		res, err := run(args, buildTimeout)
		if err != nil {
			return fmt.Errorf("%s: %w", filepath.Base(args[0]), err)
		}
		if res.Code != 0 {
			return fmt.Errorf("%s failed: %s", filepath.Base(args[0]), strings.TrimSpace(res.Stderr))
		}
	}
	return nil
}

// Remove deletes the helper. It reports false when there was none, and refuses
// to touch an application that is not ours.
func Remove(dir string) (bool, error) {
	if _, err := os.Lstat(dir); errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if !ours(dir) {
		return false, fmt.Errorf("%s is not the Zaslon notification helper", dir)
	}
	if err := os.RemoveAll(dir); err != nil {
		return false, fmt.Errorf("remove %s: %w", dir, err)
	}
	return true, nil
}

// Show posts one notification through the helper. Any error means nothing was
// posted and the caller should use its fallback. The text travels base64 encoded
// in the environment of the launch, never as part of script source.
func Show(run proc.Runner, dir, title, body string) error {
	if !Installed(dir) {
		return ErrNotInstalled
	}
	enc := base64.StdEncoding.EncodeToString
	// -n starts a fresh instance, so a helper that is still quitting does not swallow this one.
	res, err := run([]string{Open, "-n", "-a", dir, "--env", envTitle + "=" + enc([]byte(title)), "--env", envBody + "=" + enc([]byte(body))}, showTimeout)
	if err != nil {
		return fmt.Errorf("open helper: %w", err)
	}
	if res.Code != 0 {
		return fmt.Errorf("open helper failed: %s", strings.TrimSpace(res.Stderr))
	}
	return nil
}
