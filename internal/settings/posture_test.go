package settings

import (
	"slices"
	"testing"
)

func pSrc(scope Scope, json string) Source {
	return Source{Scope: scope, Path: string(scope), Data: []byte(json)}
}

func TestWideRules(t *testing.T) {
	c := MustDefaults()
	tests := []struct {
		rule string
		want bool
	}{
		{"Bash", true},
		{"Bash(*)", true},
		{"Bash(:*)", true},
		{"Bash(curl:*)", true},
		{"Bash(rm *)", true},
		{"Write(*)", true},
		{"Bash(curl https://example.com)", false},
		{"Bash(npm run test *)", false},
		{"Bash(ls:*)", false},
		{"Read(*)", false},
		{"Bash(curl:*", false},
		{"mcp__server__tool", false},
		{"", false},
	}
	for _, tt := range tests {
		if got := c.wide(tt.rule); got != tt.want {
			t.Errorf("wide(%q) = %v, want %v", tt.rule, got, tt.want)
		}
	}
}

func TestReadPostureMerge(t *testing.T) {
	c := MustDefaults()
	p := c.ReadPosture([]Source{
		pSrc(ScopeUser, `{"permissions":{"defaultMode":"bypassPermissions","allow":["Bash(curl:*)","Bash(ls)"]},"skipDangerousModePermissionPrompt":true,
			"sandbox":{"enabled":false,"excludedCommands":["docker *"],"network":{"allowedDomains":["a.com"]}}}`),
		pSrc(ScopeProject, `{"permissions":{"defaultMode":"bypassPermissions"},"skipDangerousModePermissionPrompt":true,"enableAllProjectMcpServers":true}`),
		pSrc(ScopeManaged, `{"sandbox":{"enabled":true,"allowUnsandboxedCommands":false,"excludedCommands":["docker *","git *"],"filesystem":{"denyRead":["~/"]}}}`),
		{Scope: ScopeLocal, Path: "missing"},
		pSrc(ScopeLocal, `{not json`),
	})
	if !p.Sandbox.Enabled.Value || p.Sandbox.Enabled.Scope != ScopeManaged {
		t.Errorf("managed enabled must win: %+v", p.Sandbox.Enabled)
	}
	if p.Sandbox.UnsandboxedAllowed() {
		t.Error("allowUnsandboxedCommands false is lost")
	}
	if !slices.Equal(p.Sandbox.ExcludedCommands, []string{"docker *", "git *"}) {
		t.Errorf("excluded = %v", p.Sandbox.ExcludedCommands)
	}
	if !slices.Equal(p.Sandbox.DenyRead, []string{"~/"}) || !slices.Equal(p.Sandbox.AllowedDomains, []string{"a.com"}) {
		t.Errorf("lists = %+v", p.Sandbox)
	}
	if p.DefaultMode.Scope != ScopeUser || p.DefaultMode.Value != "bypassPermissions" {
		t.Errorf("project bypass must be ignored: %+v", p.DefaultMode)
	}
	if !p.SkipDangerousPrompt.Set || p.SkipDangerousPrompt.Scope != ScopeUser {
		t.Errorf("skip prompt = %+v", p.SkipDangerousPrompt)
	}
	if !p.EnableAllProjectMcp.Value || p.EnableAllProjectMcp.Scope != ScopeProject {
		t.Errorf("mcp = %+v", p.EnableAllProjectMcp)
	}
	if len(p.WideAllow) != 1 || p.WideAllow[0].Rule != "Bash(curl:*)" {
		t.Errorf("wide = %v", p.WideAllow)
	}
	if len(p.Unreadable) != 1 {
		t.Errorf("unreadable = %v", p.Unreadable)
	}
}

func TestReadPostureProjectBypassIgnored(t *testing.T) {
	c := MustDefaults()
	p := c.ReadPosture([]Source{pSrc(ScopeProject, `{"permissions":{"defaultMode":"bypassPermissions"},"skipDangerousModePermissionPrompt":true}`)})
	if p.DefaultMode.Set || p.SkipDangerousPrompt.Set {
		t.Errorf("project scope cannot set these: %+v %+v", p.DefaultMode, p.SkipDangerousPrompt)
	}
	if !p.Sandbox.UnsandboxedAllowed() {
		t.Error("the host default allows unsandboxed retries")
	}
	if !c.IsBypassMode("bypassPermissions") || !c.IsEditMode("acceptEdits") || c.IsEditMode("default") {
		t.Error("mode helpers")
	}
}
