package settings

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"testing"
)

func TestDefaultsValid(t *testing.T) {
	c, err := Defaults()
	if err != nil {
		t.Fatal(err)
	}
	// The exported constants mirror the data for callers that need a constant.
	if got := c.Matcher(); got != Matcher {
		t.Errorf("Matcher const drifted from defaults.yml:\n%s\n%s", got, Matcher)
	}
	if c.DefaultTimeout() != DefaultTimeoutSeconds || c.MinOnFailureVersion() != MinOnFailureVersion {
		t.Error("exported constants drifted from defaults.yml")
	}
	if c.EventFor("pre") != "PreToolUse" || c.EventFor("nope") != "" {
		t.Error("EventFor")
	}
}

// TestTextIDs checks that every id the code uses exists in texts.yml and
// that no text is unused.
func TestTextIDs(t *testing.T) {
	c := MustDefaults()
	files, _ := filepath.Glob("*.go")
	used := map[string]bool{}
	re := regexp.MustCompile(`(?:Text|errorf)\("([a-z_]+\.[a-z_]+)"`)
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		src, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range re.FindAllStringSubmatch(string(src), -1) {
			used[m[1]] = true
			if !c.texts.Has(m[1]) {
				t.Errorf("%s uses the unknown text id %s", f, m[1])
			}
		}
	}
	for _, k := range c.texts.Keys() {
		if !used[k] {
			t.Errorf("text id %s is not used", k)
		}
	}
}

func TestParseConfigErrors(t *testing.T) {
	texts := textsYAML
	good := string(defaultsYAML)
	tests := []struct{ name, from, to, want string }{
		{"unknown key", "files:\n", "bogus: 1\nfiles:\n", "bogus"},
		{"empty name", "settings: settings.json", "settings: \"\"", "files.settings is empty"},
		{"bad mode", `file: "0600"`, `file: "rw"`, "octal"},
		{"big mode", `file: "0600"`, `file: "1777"`, "octal"},
		{"bad version", `"2.1.295"`, `"2.1"`, "not x.y.z"},
		{"zero timeout", "default_timeout_seconds: 10", "default_timeout_seconds: 0", "positive"},
		{"dropin suffix", "managed_dropin_file: 50-zaslon.json", "managed_dropin_file: 50-zaslon.txt", "dropin_suffix"},
		{"repeated event", "{arg: post, event: PostToolUse}", "{arg: pre, event: PostToolUse}", "repeated"},
		{"empty dir", "linux: /etc/claude-code", `linux: ""`, "managed_dirs.linux"},
		{"no matcher", `value: "*"`, `value: ""`, "hook.matcher.value is empty"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			doc := strings.Replace(good, tt.from, tt.to, 1)
			if doc == good {
				t.Fatalf("the replacement %q did not apply", tt.from)
			}
			_, err := parseConfig([]byte(doc), texts)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("err = %v, want %q", err, tt.want)
			}
		})
	}
	if _, err := parseConfig([]byte(good), []byte("- x")); err == nil {
		t.Error("broken texts must fail")
	}
	if _, err := parseConfig([]byte(": ["), texts); err == nil {
		t.Error("broken yaml must fail")
	}
}

func TestManagedTarget(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fixtures use POSIX paths (/p, /opt, /work), which are not absolute on Windows")
	}
	c := MustDefaults()
	for goos, want := range map[string]string{
		"linux":   "/etc/claude-code/managed-settings.d/50-zaslon.json",
		"darwin":  "/Library/Application Support/ClaudeCode/managed-settings.d/50-zaslon.json",
		"windows": filepath.Join(`C:\Program Files\ClaudeCode`, "managed-settings.d", "50-zaslon.json"),
	} {
		if got, ok := c.ManagedTarget(goos); !ok || got != want {
			t.Errorf("%s: %q %v", goos, got, ok)
		}
	}
	if _, ok := c.ManagedTarget("plan9"); ok {
		t.Error("an unknown platform has no managed target")
	}
	if p, ok := ManagedTarget("linux"); !ok || !strings.HasSuffix(p, "50-zaslon.json") {
		t.Error(p)
	}
	c.Files.ManagedDropinSupported = false
	if got, _ := c.ManagedTarget("linux"); got != "/etc/claude-code/managed-settings.json" {
		t.Errorf("without drop-in support: %s", got)
	}
}

func TestPlanManagedUsesSystemModes(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fixtures use POSIX paths (/p, /opt, /work), which are not absolute on Windows")
	}
	f := newFakeFS()
	m := fakeMgr(t, f)
	target := "/etc/claude-code/managed-settings.d/50-zaslon.json"
	plan, err := m.PlanInstall(target, ScopeManaged, testOpts)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.Join(plan.Notes, "\n"), "managed-settings.d") {
		t.Errorf("notes: %v", plan.Notes)
	}
	if _, err := plan.Commit(); err != nil {
		t.Fatal(err)
	}
	if f.dirs["/etc/claude-code/managed-settings.d"] != 0o755 || f.modes[target] != 0o644 {
		t.Errorf("modes: dir %v file %v", f.dirs, f.modes[target])
	}
	if !strings.Contains(string(f.files[target]), "PreToolUse") {
		t.Error("hooks not written")
	}
	// A second install is a no-op.
	again, err := m.PlanInstall(target, ScopeManaged, testOpts)
	if err != nil || again.Changed {
		t.Errorf("second plan: %v %+v", err, again)
	}
	un, err := m.PlanUninstall(target)
	if err != nil || !un.Changed {
		t.Fatal(err)
	}
	backup, err := un.Commit()
	if err != nil || !strings.Contains(backup, ".zaslon-backup-20261201T101500Z") {
		t.Errorf("backup %q %v", backup, err)
	}
}

func TestCommitWithoutClock(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fixtures use POSIX paths (/p, /opt, /work), which are not absolute on Windows")
	}
	f := newFakeFS().put("/p/s.json", "{}\n", 0o600)
	m := fakeMgr(t, f)
	m.Clock = nil
	plan, err := m.PlanInstall("/p/s.json", ScopeUser, testOpts)
	if err != nil {
		t.Fatal(err)
	}
	backup, err := plan.Commit()
	if err != nil || !strings.Contains(backup, "backup-00010101T000000Z") {
		t.Errorf("%q %v", backup, err)
	}
}

func TestPlanFaults(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fixtures use POSIX paths (/p, /opt, /work), which are not absolute on Windows")
	}
	boom := errors.New("boom")
	const path = "/p/s.json"
	tests := []struct {
		name  string
		setup func(*fakeFS)
		want  string
	}{
		{"stat fails", func(f *fakeFS) { f.put(path, "{}", 0o600); f.fail["stat:"+path] = boom }, "reading"},
		{"read fails", func(f *fakeFS) { f.put(path, "{}", 0o600); f.fail["read:"+path] = boom }, "reading"},
		{"not regular", func(f *fakeFS) { f.dirs[path] = 0o755 }, "not a regular file"},
		{"read only", func(f *fakeFS) { f.put(path, "{}", 0o400) }, "read-only"},
		{"bad json", func(f *fakeFS) { f.put(path, "{", 0o600) }, "not valid JSON"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFakeFS()
			tt.setup(f)
			_, err := fakeMgr(t, f).PlanInstall(path, ScopeUser, testOpts)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("err = %v, want %q", err, tt.want)
			}
		})
	}
}

func TestApplyFaults(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fixtures use POSIX paths (/p, /opt, /work), which are not absolute on Windows")
	}
	boom := errors.New("boom")
	const path = "/p/s.json"
	plan := func(t *testing.T, f *fakeFS) *Plan {
		t.Helper()
		p, err := fakeMgr(t, f).PlanInstall(path, ScopeUser, testOpts)
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	t.Run("mkdir fails", func(t *testing.T) {
		f := newFakeFS()
		f.fail["mkdir:/p"] = boom
		if _, err := plan(t, f).Apply(fixedNow); !errors.Is(err, boom) {
			t.Error(err)
		}
	})
	t.Run("write fails", func(t *testing.T) {
		f := newFakeFS().put(path, "{}\n", 0o600)
		p := plan(t, f)
		f.fail["write:"+path] = boom
		if b, err := p.Apply(fixedNow); !errors.Is(err, boom) || b == "" {
			t.Errorf("backup %q err %v", b, err)
		}
	})
	t.Run("reread fails", func(t *testing.T) {
		f := newFakeFS().put(path, "{}\n", 0o600)
		p := plan(t, f)
		f.fail["read:"+path] = boom
		if _, err := p.Apply(fixedNow); !errors.Is(err, boom) {
			t.Error(err)
		}
	})
	t.Run("backup fails", func(t *testing.T) {
		f := newFakeFS().put(path, "{}\n", 0o600)
		p := plan(t, f)
		f.fail["excl:"+path+".zaslon-backup-20261201T101500Z"] = boom
		if _, err := p.Apply(fixedNow); !errors.Is(err, boom) {
			t.Error(err)
		}
	})
	t.Run("backup names run out", func(t *testing.T) {
		f := newFakeFS().put(path, "{}\n", 0o600)
		p := plan(t, f)
		base := path + ".zaslon-backup-20261201T101500Z"
		f.put(base, "", 0o600)
		for i := 1; i <= 99; i++ {
			f.put(base+"-"+strconv.Itoa(i), "", 0o600)
		}
		if _, err := p.Apply(fixedNow); !errors.Is(err, fs.ErrExist) {
			t.Error(err)
		}
	})
}

func TestValidateBinaryFaults(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fixtures use POSIX paths (/p, /opt, /work), which are not absolute on Windows")
	}
	boom := errors.New("boom")
	const bin = "/opt/z/zaslon"
	good := func() *fakeFS {
		f := newFakeFS().put(bin, "x", 0o755)
		f.dirs["/opt/z"] = 0o755
		return f
	}
	if err := fakeMgr(t, good()).ValidateBinary(bin, "/work"); err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name  string
		setup func(*fakeFS)
		path  string
		want  string
	}{
		{"relative", func(*fakeFS) {}, "zaslon", "not an absolute"},
		{"eval fails", func(f *fakeFS) { f.fail["eval:"+bin] = boom }, bin, "boom"},
		{"stat fails", func(f *fakeFS) { f.fail["stat:"+bin] = boom }, bin, "boom"},
		{"dir stat fails", func(f *fakeFS) { f.fail["stat:/opt/z"] = boom }, bin, "boom"},
		{"not executable", func(f *fakeFS) { f.modes[bin] = 0o644 }, bin, "not an executable"},
		{"writable", func(f *fakeFS) { f.modes[bin] = 0o775 }, bin, "writable by group"},
		{"dir writable", func(f *fakeFS) { f.dirs["/opt/z"] = 0o777 }, bin, "directory"},
		{"in project", func(f *fakeFS) {
			f.links[bin] = "/work/zaslon"
			f.put("/work/zaslon", "x", 0o755)
			f.dirs["/work"] = 0o755
		}, bin, "inside the project"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := good()
			tt.setup(f)
			err := fakeMgr(t, f).ValidateBinary(tt.path, "/work")
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("err = %v, want %q", err, tt.want)
			}
		})
	}
}
