package main

import (
	"runtime"
	"testing"
)

func TestBuildEnvWiresEverything(t *testing.T) {
	env, err := buildEnv("")
	if err != nil {
		t.Fatal(err)
	}
	if env.In == nil || env.Out == nil || env.Err == nil || env.Getenv == nil || env.Now == nil || env.Sleep == nil ||
		env.FS == nil || env.SettingsFS == nil || env.Runner == nil || env.Fetcher == nil || env.StateDir == nil ||
		env.Engine == nil || env.Msg == nil {
		t.Errorf("an Env field is not set: %+v", env)
	}
	if env.Platform.GOOS == "" || env.Platform.Cwd == "" || env.Platform.Binary == "" {
		t.Errorf("platform = %+v", env.Platform)
	}
}

func TestAbsOrEmpty(t *testing.T) {
	abs := "/a/b"
	if runtime.GOOS == "windows" {
		abs = t.TempDir() // a path without a drive letter is not absolute on Windows
	}
	if absOrEmpty(abs) != abs || absOrEmpty("a/b") != "" || absOrEmpty("") != "" {
		t.Error("absOrEmpty is wrong")
	}
}

func TestHostPath(t *testing.T) {
	want := "/c/Users/me"
	if runtime.GOOS == "windows" {
		want = `C:\Users\me`
	}
	if got := hostPath("/c/Users/me"); got != want {
		t.Errorf("hostPath = %q, want %q", got, want)
	}
	if got := hostPath("/etc/hosts"); got != "/etc/hosts" {
		t.Errorf("hostPath of a POSIX path = %q", got)
	}
}
