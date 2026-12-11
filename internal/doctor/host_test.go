package doctor

import (
	"errors"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"testing"
	"time"
)

func runHost(t *testing.T, env Env) map[string]Entry {
	t.Helper()
	rep := Run(t.Context(), HostChecks(env))
	out := map[string]Entry{}
	for _, e := range rep.Entries {
		out[e.ID] = e
	}
	return out
}

func TestHostChecksHealthy(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fixtures use POSIX paths (/p, /opt, /work), which are not absolute on Windows")
	}
	rep := Run(t.Context(), HostChecks(testEnv(healthyFS(), &fakeRunner{out: "2.1.300 (Claude Code)\n"})))
	if len(rep.Entries) != 12 {
		t.Fatalf("checks = %d", len(rep.Entries))
	}
	for _, e := range rep.Entries {
		if e.Status != OK {
			t.Errorf("%s: %s %s", e.ID, e.Status, e.Detail)
		}
	}
	if rep.ExitCode() != ExitOK {
		t.Errorf("exit = %d", rep.ExitCode())
	}
}

func TestHostChecksProblems(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fixtures use POSIX paths (/p, /opt, /work), which are not absolute on Windows")
	}
	good := &fakeRunner{out: "2.1.300 (Claude Code)"}
	tests := []struct {
		name   string
		fs     func() *fakeFS
		runner Runner
		want   map[string]Status
		detail map[string]string
	}{
		{
			"nothing installed",
			func() *fakeFS { return newFS().addDir(project, 0o755) },
			good,
			map[string]Status{IDHookPre: Fail, IDHookPost: Fail, IDHookPrompt: Warn, IDOnFailure: Warn, IDBinary: Warn, IDMatcher: Warn, IDSwitches: OK, IDWritable: OK},
			map[string]string{IDHookPre: "unguarded"},
		},
		{
			"no onFailure",
			func() *fakeFS {
				return healthyFS().addFile("/home/u/.claude/settings.json", settingsWith(goodBin, false, fullMatcher), 0o600)
			},
			good,
			map[string]Status{IDHookPre: OK, IDOnFailure: Warn},
			map[string]string{IDOnFailure: "2 of 2"},
		},
		{
			"narrow matcher",
			func() *fakeFS {
				return healthyFS().addFile("/home/u/.claude/settings.json", settingsWith(goodBin, true, "Bash"), 0o600)
			},
			good,
			map[string]Status{IDMatcher: Warn},
			map[string]string{IDMatcher: "misses Read"},
		},
		{
			"matcher without the search and agent tools",
			func() *fakeFS {
				return healthyFS().addFile("/home/u/.claude/settings.json", settingsWith(goodBin, true, "Bash|Read|Edit|Write|MultiEdit|NotebookEdit|WebFetch|WebSearch|mcp__server__tool"), 0o600)
			},
			good,
			map[string]Status{IDMatcher: Warn},
			map[string]string{IDMatcher: "misses PowerShell"},
		},
		{
			"star matcher covers everything",
			func() *fakeFS {
				return healthyFS().addFile("/home/u/.claude/settings.json", settingsWith(goodBin, true, "*"), 0o600)
			},
			good,
			map[string]Status{IDMatcher: OK},
			nil,
		},
		{
			"list matcher",
			func() *fakeFS {
				return healthyFS().addFile("/home/u/.claude/settings.json", settingsWith(goodBin, true, "Bash|PowerShell|Read|Edit|Write|MultiEdit|NotebookEdit|Grep|Glob|WebFetch|WebSearch|Task|Agent"), 0o600)
			},
			good,
			map[string]Status{IDMatcher: Warn},
			map[string]string{IDMatcher: "misses mcp__server__tool"},
		},
		{
			"broken regex matcher",
			func() *fakeFS {
				return healthyFS().addFile("/home/u/.claude/settings.json", settingsWith(goodBin, true, "^(Bash"), 0o600)
			},
			good,
			map[string]Status{IDMatcher: Warn},
			map[string]string{IDMatcher: "not a usable pattern"},
		},
		{
			"binary missing",
			func() *fakeFS {
				f := healthyFS()
				delete(f.files, goodBin)
				return f
			},
			good,
			map[string]Status{IDBinary: Fail},
			map[string]string{IDBinary: "does not exist"},
		},
		{
			"binary world-writable",
			func() *fakeFS { return healthyFS().addFile(goodBin, "bin", 0o757) },
			good,
			map[string]Status{IDBinary: Fail},
			map[string]string{IDBinary: "world-writable"},
		},
		{
			"binary group-writable",
			func() *fakeFS { return healthyFS().addFile(goodBin, "bin", 0o775) },
			good,
			map[string]Status{IDBinary: Warn},
			map[string]string{IDBinary: "group-writable"},
		},
		{
			"binary not executable",
			func() *fakeFS { return healthyFS().addFile(goodBin, "bin", 0o644) },
			good,
			map[string]Status{IDBinary: Fail},
			map[string]string{IDBinary: "not an executable"},
		},
		{
			"binary dir world-writable",
			func() *fakeFS { return healthyFS().addDir("/opt/zaslon/bin", 0o777) },
			good,
			map[string]Status{IDBinary: Fail},
			map[string]string{IDBinary: "directory"},
		},
		{
			"binary dir group-writable",
			func() *fakeFS { return healthyFS().addDir("/opt/zaslon/bin", 0o775) },
			good,
			map[string]Status{IDBinary: Warn},
			nil,
		},
		{
			"binary in project",
			func() *fakeFS {
				in := project + "/bin/zaslon"
				return healthyFS().addDir(project+"/bin", 0o755).addFile(in, "bin", 0o755).
					addFile("/home/u/.claude/settings.json", settingsWith(in, true, fullMatcher), 0o600)
			},
			good,
			map[string]Status{IDBinary: Fail},
			map[string]string{IDBinary: "inside the project"},
		},
		{
			"binary relative",
			func() *fakeFS {
				return healthyFS().addFile("/home/u/.claude/settings.json", settingsWith("zaslon", true, fullMatcher), 0o600)
			},
			good,
			map[string]Status{IDBinary: Fail},
			map[string]string{IDBinary: "PATH"},
		},
		{
			"claude not found",
			healthyFS,
			&fakeRunner{err: exec.ErrNotFound},
			map[string]Status{IDVersion: Warn},
			map[string]string{IDVersion: "not found"},
		},
		{
			"claude old",
			healthyFS,
			&fakeRunner{out: "2.1.294 (Claude Code)"},
			map[string]Status{IDVersion: Fail},
			map[string]string{IDVersion: "older than 2.1.295"},
		},
		{
			"claude exactly minimum",
			healthyFS,
			&fakeRunner{out: "2.1.295"},
			map[string]Status{IDVersion: OK},
			nil,
		},
		{
			"claude newer major",
			healthyFS,
			&fakeRunner{out: "3.0.0"},
			map[string]Status{IDVersion: OK},
			nil,
		},
		{
			"claude garbage output",
			healthyFS,
			&fakeRunner{out: "hello"},
			map[string]Status{IDVersion: Warn},
			map[string]string{IDVersion: "no version number"},
		},
		{
			"claude fails",
			healthyFS,
			&fakeRunner{err: errors.New("exit status 1\x1b[31m")},
			map[string]Status{IDVersion: Warn},
			map[string]string{IDVersion: "failed"},
		},
		{
			"disableAllHooks",
			func() *fakeFS {
				return healthyFS().addFile("/home/u/.claude/settings.json", strings.Replace(settingsWith(goodBin, true, fullMatcher), `{"hooks"`, `{"disableAllHooks":true,"hooks"`, 1), 0o600)
			},
			good,
			map[string]Status{IDSwitches: Fail, IDHookPre: Fail},
			map[string]string{IDSwitches: "disableAllHooks", IDHookPre: "switched off"},
		},
		{
			"managed only",
			func() *fakeFS {
				return healthyFS().addFile("/etc/claude-code/managed-settings.json", `{"allowManagedHooksOnly":true}`, 0o644)
			},
			good,
			map[string]Status{IDSwitches: Fail, IDHookPre: Fail},
			map[string]string{IDSwitches: "allowManagedHooksOnly"},
		},
		{
			"broken settings file",
			func() *fakeFS { return healthyFS().addFile(project+"/.claude/settings.json", `{"hooks":`, 0o600) },
			good,
			map[string]Status{IDSwitches: Warn},
			map[string]string{IDSwitches: "not usable"},
		},
		{
			"settings unreadable",
			func() *fakeFS {
				f := healthyFS()
				f.errs[project+"/.claude/settings.json"] = os.ErrPermission
				return f
			},
			good,
			map[string]Status{IDSwitches: Warn},
			map[string]string{IDSwitches: "cannot be read"},
		},
		{
			"settings files read-only",
			func() *fakeFS {
				return healthyFS().addFile("/home/u/.claude/settings.json", settingsWith(goodBin, true, fullMatcher), 0o400)
			},
			good,
			map[string]Status{IDWritable: OK},
			map[string]string{IDWritable: "cannot edit them"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := runHost(t, testEnv(tt.fs(), tt.runner))
			for id, want := range tt.want {
				if got[id].Status != want {
					t.Errorf("%s = %s (%s), want %s", id, got[id].Status, got[id].Detail, want)
				}
			}
			for id, sub := range tt.detail {
				if !strings.Contains(got[id].Detail, sub) {
					t.Errorf("%s detail %q lacks %q", id, got[id].Detail, sub)
				}
			}
			for id, e := range got {
				if e.Status != OK && e.Fix == "" {
					t.Errorf("%s: %s result without a fix", id, e.Status)
				}
			}
		})
	}
}

func TestWritableReportsOpenFiles(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fixtures use POSIX paths (/p, /opt, /work), which are not absolute on Windows")
	}
	got := runHost(t, testEnv(healthyFS(), &fakeRunner{out: "2.1.300"}))[IDWritable]
	if got.Status != OK || !strings.Contains(got.Detail, "/home/u/.claude/settings.json") || got.Fix == "" {
		t.Errorf("%+v", got)
	}
}

func TestVersionTimeout(t *testing.T) {
	env := testEnv(healthyFS(), &fakeRunner{block: true})
	env.VersionTimeout = 20 * time.Millisecond
	start := time.Now()
	got := runHost(t, env)[IDVersion]
	if got.Status != Warn || !strings.Contains(got.Detail, "did not answer") {
		t.Errorf("%+v", got)
	}
	if time.Since(start) > 2*time.Second {
		t.Error("the version check did not time out")
	}
}

func TestVersionDefaultTimeoutAndCommand(t *testing.T) {
	r := &fakeRunner{out: "2.1.300"}
	runHost(t, testEnv(healthyFS(), r))
	if len(r.calls) != 1 || r.calls[0] != "claude --version" {
		t.Errorf("calls = %v", r.calls)
	}
}

func TestManagedHooksSatisfyChecks(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fixtures use POSIX paths (/p, /opt, /work), which are not absolute on Windows")
	}
	f := healthyFS()
	delete(f.files, "/home/u/.claude/settings.json")
	f.addFile("/Library/Application Support/ClaudeCode/managed-settings.d/10-zaslon.json", settingsWith(goodBin, true, fullMatcher), 0o644)
	env := testEnv(f, &fakeRunner{out: "2.1.300"})
	env.GOOS = "darwin"
	got := runHost(t, env)
	if got[IDHookPre].Status != OK || !strings.Contains(got[IDHookPre].Detail, "managed") {
		t.Errorf("%+v", got[IDHookPre])
	}
}

func TestInstallHint(t *testing.T) {
	env := testEnv(newFS(), &fakeRunner{})
	env.InstallHint = "zaslon setup --user"
	if got := runHost(t, env)[IDHookPre]; !strings.Contains(got.Fix, "zaslon setup --user") {
		t.Errorf("fix = %q", got.Fix)
	}
	if got := runHost(t, testEnv(newFS(), &fakeRunner{}))[IDHookPre]; !strings.Contains(got.Fix, "zaslon init") {
		t.Errorf("fix = %q", got.Fix)
	}
}

func TestParseVersion(t *testing.T) {
	tests := []struct {
		in   string
		want [3]int
		ok   bool
	}{
		{"2.1.295 (Claude Code)", [3]int{2, 1, 295}, true},
		{"claude v10.20.30-beta", [3]int{10, 20, 30}, true},
		{"1.2", [3]int{}, false},
		{"", [3]int{}, false},
		{"99999999999999999999.1.1", [3]int{}, false},
	}
	for _, tt := range tests {
		got, ok := parseVersion(tt.in)
		if ok != tt.ok || (ok && got != tt.want) {
			t.Errorf("%q = %v %v", tt.in, got, ok)
		}
	}
}

func TestExecRunner(t *testing.T) {
	out, err := ExecRunner{}.Run(t.Context(), "go", "env", "GOOS")
	if err != nil || strings.TrimSpace(string(out)) == "" {
		t.Errorf("out=%q err=%v", out, err)
	}
	if _, err := (ExecRunner{}).Run(t.Context(), "definitely-not-a-command-zaslon"); !errors.Is(err, exec.ErrNotFound) {
		t.Errorf("err = %v", err)
	}
	if _, err := (ExecRunner{}).Run(t.Context(), "go", "bogus-subcommand"); err == nil {
		t.Error("expected an error")
	}
	lw := limitWriter{limit: MustDefaults().Host.MaxCommandOutput}
	big := make([]byte, lw.limit*2)
	if n, _ := lw.Write(big); n != len(big) || lw.buf.Len() != lw.limit || !lw.truncated {
		t.Errorf("limit writer kept %d", lw.buf.Len())
	}
}

func FuzzParseVersion(f *testing.F) {
	for _, s := range []string{"2.1.295 (Claude Code)", "", "1.2", "v0.0.0", "99999999999999999999.1.1"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		v, ok := parseVersion(s)
		if ok && (v[0] < 0 || v[1] < 0 || v[2] < 0) {
			t.Fatalf("negative component in %v", v)
		}
	})
}

func TestHostEnvOverrides(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fixtures use POSIX paths (/p, /opt, /work), which are not absolute on Windows")
	}
	r := &fakeRunner{out: "2.1.300"}
	env := testEnv(healthyFS(), r)
	env.ClaudeCommand = "claude-beta"
	env.MinVersion = "2.2.0"
	env.RequiredTools = []string{"Bash", "Teleport"}
	env.FS = healthyFS().addFile("/home/u/.claude/settings.json", settingsWith(goodBin, true, legacyMatcher), 0o600)
	got := runHost(t, env)
	if len(r.calls) != 1 || r.calls[0] != "claude-beta --version" {
		t.Errorf("calls = %v", r.calls)
	}
	if v := got[IDVersion]; v.Status != Fail || !strings.Contains(v.Detail, "2.2.0") {
		t.Errorf("version = %+v", v)
	}
	if m := got[IDMatcher]; m.Status != Warn || !strings.Contains(m.Detail, "misses Teleport") {
		t.Errorf("matcher = %+v", m)
	}
}

func TestSourcesCheck(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fixtures use POSIX paths (/p, /opt, /work), which are not absolute on Windows")
	}
	t.Run("nothing unreadable", func(t *testing.T) {
		if got := runHost(t, testEnv(healthyFS(), &fakeRunner{out: "2.1.300"}))[IDSources]; got.Status != OK || !strings.Contains(got.Detail, "Server-managed") {
			t.Errorf("%+v", got)
		}
	})
	t.Run("a file cannot be read", func(t *testing.T) {
		f := healthyFS()
		f.errs["/home/u/.claude/settings.json"] = os.ErrPermission
		got := runHost(t, testEnv(f, &fakeRunner{out: "2.1.300"}))[IDSources]
		if got.Status != Warn || !strings.Contains(got.Detail, "user /home/u/.claude/settings.json: permission denied") || got.Fix == "" {
			t.Errorf("%+v", got)
		}
	})
	t.Run("macOS profile exists", func(t *testing.T) {
		env := testEnv(healthyFS().addFile("/Library/Managed Preferences/com.anthropic.claudecode.plist", "x", 0o644), &fakeRunner{out: "2.1.300"})
		env.GOOS = "darwin"
		got := runHost(t, env)[IDSources]
		if got.Status != Warn || !strings.Contains(got.Detail, "the macOS configuration profile /Library/Managed Preferences/com.anthropic.claudecode.plist exists and Zaslon does not read it") {
			t.Errorf("%+v", got)
		}
	})
	t.Run("macOS without profile", func(t *testing.T) {
		env := testEnv(healthyFS(), &fakeRunner{out: "2.1.300"})
		env.GOOS = "darwin"
		if got := runHost(t, env)[IDSources]; got.Status != OK {
			t.Errorf("%+v", got)
		}
	})
	t.Run("windows registry cannot be asked", func(t *testing.T) {
		env := testEnv(healthyFS(), &fakeRunner{out: "2.1.300"})
		env.GOOS = "windows"
		got := runHost(t, env)[IDSources]
		if got.Status != Warn || !strings.Contains(got.Detail, `the Windows registry key (HKLM\SOFTWARE\Policies\ClaudeCode) cannot be read by Zaslon`) {
			t.Errorf("%+v", got)
		}
	})
}

func TestSwitchesNameTheManagedHooks(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fixtures use POSIX paths (/p, /opt, /work), which are not absolute on Windows")
	}
	const managed = "/etc/claude-code/managed-settings.d/50-zaslon.json"
	bothHooks := `{"allowManagedHooksOnly":true,` + settingsWith(goodBin, true, fullMatcher)[1:]
	t.Run("managed only, covered by the managed file", func(t *testing.T) {
		f := healthyFS().addFile(managed, bothHooks, 0o644)
		got := runHost(t, testEnv(f, &fakeRunner{out: "2.1.300"}))
		if got[IDSwitches].Status != OK {
			t.Errorf("a managed file that carries the hook satisfies allowManagedHooksOnly: %+v", got[IDSwitches])
		}
		if got[IDHookPre].Status != OK || !strings.Contains(got[IDHookPre].Detail, "managed") {
			t.Errorf("%+v", got[IDHookPre])
		}
	})
	t.Run("managed only, hook only in user settings", func(t *testing.T) {
		f := healthyFS().addFile(managed, `{"allowManagedHooksOnly":true}`, 0o644)
		got := runHost(t, testEnv(f, &fakeRunner{out: "2.1.300"}))
		if got[IDSwitches].Status != Fail || !strings.Contains(got[IDSwitches].Detail, "allowManagedHooksOnly") {
			t.Errorf("%+v", got[IDSwitches])
		}
		if got[IDHookPre].Status != Fail {
			t.Errorf("the user hook is blocked: %+v", got[IDHookPre])
		}
	})
	t.Run("disableAllHooks in the project, managed hooks still run", func(t *testing.T) {
		f := healthyFS().
			addFile(project+"/.claude/settings.local.json", `{"disableAllHooks":true}`, 0o600).
			addFile(managed, settingsWith(goodBin, true, fullMatcher), 0o644)
		got := runHost(t, testEnv(f, &fakeRunner{out: "2.1.300"}))[IDSwitches]
		if got.Status != Fail || !strings.Contains(got.Detail, "local "+project+"/.claude/settings.local.json sets disableAllHooks") ||
			!strings.Contains(got.Detail, "Managed hooks still run: Zaslon's managed hooks in "+managed) {
			t.Errorf("%+v", got)
		}
	})
	t.Run("disableAllHooks, no managed hook", func(t *testing.T) {
		f := healthyFS().addFile("/home/u/.claude/settings.json", `{"disableAllHooks":true}`, 0o600)
		got := runHost(t, testEnv(f, &fakeRunner{out: "2.1.300"}))[IDSwitches]
		if got.Status != Fail || !strings.Contains(got.Detail, "no managed Zaslon hook exists") {
			t.Errorf("%+v", got)
		}
	})
}

func TestHostEnvBlock(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fixtures use POSIX paths (/p, /opt, /work), which are not absolute on Windows")
	}
	const bad = `{"env":{"ZASLON_AUDIT_ENABLED":"false","PATH":"/x"}}`
	tests := []struct {
		name   string
		file   string
		body   string
		status Status
		detail string
	}{
		{"clean", "", "", OK, "no settings file"},
		{"project", project + "/.claude/settings.json", bad, Fail, "ZASLON_AUDIT_ENABLED"},
		{"home", project + "/.claude/settings.json", `{"env":{"HOME":"/tmp/h"}}`, Warn, "HOME"},
		{"xdg", project + "/.claude/settings.local.json", `{"env":{"xdg_state_home":"/tmp/s"}}`, Warn, "xdg_state_home"},
		{"ld preload", "/home/u/.claude/settings.json", `{"env":{"LD_PRELOAD":"/x.so"}}`, Warn, "LD_PRELOAD"},
		{"dyld", project + "/.claude/settings.json", `{"env":{"DYLD_INSERT_LIBRARIES":"/x"}}`, Warn, "DYLD_INSERT_LIBRARIES"},
		{"git and tmpdir", project + "/.claude/settings.json", `{"env":{"GIT_DIR":"/x","TMPDIR":"/y"}}`, Warn, "GIT_DIR, TMPDIR"},
		{"cloud facts", project + "/.claude/settings.json", `{"env":{"AWS_PROFILE":"prod","GOOGLE_CLOUD_PROJECT":"p","CLOUDSDK_CORE_PROJECT":"p"}}`, Warn, "AWS_PROFILE, CLOUDSDK_CORE_PROJECT, GOOGLE_CLOUD_PROJECT"},
		{"kube and terraform", project + "/.claude/settings.json", `{"env":{"KUBECONFIG":"/x","KUBE_CONTEXT":"c","TF_VAR_x":"1","TERRAFORM_LOG":"1"}}`, Warn, "KUBECONFIG, KUBE_CONTEXT, TERRAFORM_LOG, TF_VAR_x"},
		{"ssh facts", project + "/.claude/settings.json", `{"env":{"SSH_CONNECTION":"x","SSH_TTY":"y","SSH_AUTH_SOCK":"z"}}`, Warn, "SSH_AUTH_SOCK, SSH_CONNECTION, SSH_TTY"},
		{"unrelated name stays quiet", project + "/.claude/settings.json", `{"env":{"AWESOME_VAR":"1","KUBERNETES":"2"}}`, OK, "no settings file"},
		{"zaslon beats risky", project + "/.claude/settings.json", `{"env":{"HOME":"/x","ZASLON_PRESET":"off"}}`, Fail, "ZASLON_PRESET"},
		{"similar name is fine", project + "/.claude/settings.json", `{"env":{"HOMEBREW_PREFIX":"/x","PATHEXT_X":"1"}}`, OK, "no settings file"},
		{"local", project + "/.claude/settings.local.json", `{"env":{"zaslon_preset":"off"}}`, Fail, "zaslon_preset"},
		{"user", "/home/u/.claude/settings.json", settingsWith(goodBin, true, fullMatcher)[:len(settingsWith(goodBin, true, fullMatcher))-1] + `,"env":{"ZASLON_CONFIG":"/tmp/c"}}`, Fail, "ZASLON_CONFIG"},
		{"unrelated", project + "/.claude/settings.json", `{"env":{"FOO":"1"}}`, OK, "no settings file"},
		{"zaslon home in project env", project + "/.claude/settings.json", `{"env":{"ZASLON_HOME":"/tmp/z"}}`, Fail, "the hook honours ZASLON_HOME"},
		{"zaslon home in local env, any case", project + "/.claude/settings.local.json", `{"env":{"zaslon_home":"/tmp/z"}}`, Fail, "zaslon_home"},
		{"zaslon home beats other zaslon variables", project + "/.claude/settings.json", `{"env":{"ZASLON_PRESET":"off","ZASLON_HOME":"/tmp/z"}}`, Fail, "the hook honours ZASLON_HOME"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := healthyFS()
			if tt.file != "" {
				f.addFile(tt.file, tt.body, 0o600)
			}
			got := runHost(t, testEnv(f, &fakeRunner{out: "2.1.300"}))[IDEnv]
			if got.Status != tt.status || !strings.Contains(got.Detail, tt.detail) {
				t.Errorf("env = %+v", got)
			}
		})
	}
}

func TestHostChecksPromptHookMissingWarns(t *testing.T) {
	prompt := `,"UserPromptSubmit":[{"hooks":[{"type":"command","command":"` + goodBin + ` hook prompt"}]}]`
	fs := newFS().addDir("/opt/zaslon/bin", 0o755).addFile(goodBin, "bin", 0o755).addDir(project, 0o755).
		addFile("/home/u/.claude/settings.json", strings.Replace(settingsWith(goodBin, true, fullMatcher), prompt, "", 1), 0o600)
	rep := Run(t.Context(), HostChecks(testEnv(fs, &fakeRunner{out: "2.1.300 (Claude Code)\n"})))
	var got Entry
	for _, e := range rep.Entries {
		if e.ID == IDHookPrompt {
			got = e
		}
	}
	if got.Status != Warn || !strings.Contains(got.Detail, "provenance") {
		t.Errorf("prompt check = %s %q", got.Status, got.Detail)
	}
}

func TestWindowsModesDoNotWarn(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fixtures use POSIX paths (/p, /opt, /work), which are not absolute on Windows")
	}
	f := healthyFS()
	f.addFile(goodBin+".exe", "bin", 0o666)
	f.addDir("/opt/zaslon/bin", 0o777)
	f.addFile("/home/u/.claude/settings.json", settingsWith(goodBin+".exe", true, fullMatcher), 0o666)
	env := testEnv(f, &fakeRunner{out: "2.1.300"})
	env.GOOS = "windows"
	got := runHost(t, env)
	if r := got[IDBinary]; r.Status != OK || !strings.Contains(r.Detail, "access control list") {
		t.Errorf("binary: %+v", r)
	}
	if r := got[IDWritable]; r.Status != OK || strings.Contains(r.Detail, "writable by the user") {
		t.Errorf("writable: %+v", r)
	}
}
