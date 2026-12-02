package doctor

import (
	"errors"
	"runtime"
	"strings"
	"testing"
)

const userSettings = "/home/u/.claude/settings.json"

func sandboxResult(t *testing.T, body, goos string, have ...string) Entry {
	t.Helper()
	fsys := healthyFS().addFile(project+"/.claude/settings.local.json", body, 0o600)
	env := testEnv(fsys, &fakeRunner{out: "2.1.300"})
	env.GOOS = goos
	env.LookPath = func(name string) (string, error) {
		for _, h := range have {
			if h == name {
				return "/usr/bin/" + name, nil
			}
		}
		return "", errors.New("not found")
	}
	return runHost(t, env)[IDSandbox]
}

func TestSandboxCheck(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fixtures use POSIX paths (/p, /opt, /work), which are not absolute on Windows")
	}
	const strict = `{"sandbox":{"enabled":true,"failIfUnavailable":true,"allowUnsandboxedCommands":false}}`
	tests := []struct {
		name, body, goos string
		have             []string
		status           Status
		detail, fix      []string
	}{
		{"no sandbox is information", `{}`, "linux", nil, OK, []string{"sandbox is off"}, []string{"/sandbox"}},
		{"strict sandbox", strict, "darwin", nil, OK, []string{"sandbox is on (local)"}, nil},
		{"strict sandbox on linux with tools", strict, "linux", []string{"bwrap", "socat"}, OK, nil, nil},
		{"missing prerequisites", strict, "linux", []string{"socat"}, Warn, []string{"bwrap"}, []string{"bubblewrap"}},
		{"windows", strict, "windows", nil, Warn, []string{"no host sandbox"}, []string{"WSL2"}},
		{
			"open sandbox", `{"sandbox":{"enabled":true,"excludedCommands":["docker *"],"filesystem":{"disabled":true}}}`, "darwin", nil, Warn,
			[]string{"retried outside", "failIfUnavailable", "docker *", "filesystem.disabled"},
			[]string{"allowUnsandboxedCommands to false"},
		},
		{"bypass in local scope is ignored by the host", `{"permissions":{"defaultMode":"bypassPermissions"}}`, "linux", nil, OK, nil, nil},
		{
			"wide allow", `{"permissions":{"allow":["Bash(*)","Bash(curl:*)","Bash(ls)"]}}`, "linux", nil, Warn,
			[]string{"Bash(*) (local)", "Bash(curl:*) (local)", "Zaslon is the only check"},
			[]string{"permissions.ask"},
		},
		{"mcp", `{"enableAllProjectMcpServers":true}`, "linux", nil, Warn, []string{"enableAllProjectMcpServers"}, []string{"enabledMcpjsonServers"}},
		{"skip prompt", `{"skipDangerousModePermissionPrompt":true}`, "linux", nil, Warn, []string{"skipDangerousModePermissionPrompt"}, []string{"confirmation"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := sandboxResult(t, tt.body, tt.goos, tt.have...)
			if got.Status != tt.status {
				t.Fatalf("status = %s (%s)", got.Status, got.Detail)
			}
			for _, w := range tt.detail {
				if !strings.Contains(got.Detail, w) {
					t.Errorf("detail %q lacks %q", got.Detail, w)
				}
			}
			for _, w := range tt.fix {
				if !strings.Contains(got.Fix, w) {
					t.Errorf("fix %q lacks %q", got.Fix, w)
				}
			}
			if got.Status == Warn && got.Fix == "" {
				t.Error("a warning needs a fix")
			}
		})
	}
}

func TestSandboxBypassInUserSettings(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fixtures use POSIX paths (/p, /opt, /work), which are not absolute on Windows")
	}
	fsys := healthyFS().addFile(userSettings, `{"permissions":{"defaultMode":"bypassPermissions"}}`, 0o600)
	got := runHost(t, testEnv(fsys, &fakeRunner{out: "2.1.300"}))[IDSandbox]
	if got.Status != Warn || !strings.Contains(got.Detail, "bypassPermissions (user)") || !strings.Contains(got.Fix, "disableBypassPermissionsMode") {
		t.Errorf("got %s %q %q", got.Status, got.Detail, got.Fix)
	}
}
