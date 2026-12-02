package main

import (
	"encoding/json"
	"strings"
	"testing"
)

// redirectAnswer is the part of a PreToolUse answer the redirect tests read.
type redirectAnswer struct {
	HookSpecificOutput struct {
		PermissionDecision string         `json:"permissionDecision"`
		UpdatedInput       map[string]any `json:"updatedInput"`
	} `json:"hookSpecificOutput"`
	SystemMessage string `json:"systemMessage"`
}

func (s sandbox) redirectCall(t *testing.T, command string) redirectAnswer {
	t.Helper()
	stdout, stderr, code := s.run(t, s.pre("Bash", `{"command":`+quote(command)+`,"description":"d"}`), "hook", "pre")
	if code != 0 {
		t.Fatalf("exit %d, stderr %s", code, stderr)
	}
	var a redirectAnswer
	if stdout != "" {
		if err := json.Unmarshal([]byte(stdout), &a); err != nil {
			t.Fatalf("stdout is not JSON: %q", stdout)
		}
	}
	return a
}

// TestRedirectEndToEnd runs the real binary and the built-in packs: redirect is
// off by default, on it rewrites a reset and a chmod into their reversible
// forms, and a call it must not touch keeps its plain verdict.
func TestRedirectEndToEnd(t *testing.T) {
	s := newSandbox(t)
	if a := s.redirectCall(t, "git reset --hard"); a.HookSpecificOutput.PermissionDecision != "ask" || a.HookSpecificOutput.UpdatedInput != nil {
		t.Fatalf("default: %+v, want a plain ask", a)
	}

	s.writeConfig(t, "redirect:\n  enabled: true\n  rules: [git.*, filesystem.rm-recursive-project, privilege.chmod-world-writable, selfprotect.*]\n")
	a := s.redirectCall(t, "git reset --hard")
	if a.HookSpecificOutput.PermissionDecision != "ask" || !strings.HasPrefix(a.HookSpecificOutput.UpdatedInput["command"].(string), "git stash push -u") {
		t.Errorf("reset: %+v, want an ask with the stash command", a)
	}
	if a.HookSpecificOutput.UpdatedInput["description"] != "d" || !strings.Contains(a.SystemMessage, "git.reset-hard") {
		t.Errorf("reset: input fields or notice lost: %+v", a)
	}

	a = s.redirectCall(t, "chmod -R 777 build")
	if got, _ := a.HookSpecificOutput.UpdatedInput["command"].(string); a.HookSpecificOutput.PermissionDecision != "ask" || got != "chmod -R u+rwX,go-w build" {
		t.Errorf("chmod: %+v, want the narrower mode", a)
	}

	for _, plain := range []string{"git reset --hard origin/main", "chmod 777 build; ls", "git push --force origin main"} {
		if got := s.redirectCall(t, plain); got.HookSpecificOutput.UpdatedInput != nil {
			t.Errorf("%q was rewritten: %+v", plain, got)
		}
	}

	s.writeConfig(t, "redirect:\n  enabled: true\n  auto_run: true\n  rules: [git.*]\n")
	if a := s.redirectCall(t, "git reset --hard"); a.HookSpecificOutput.PermissionDecision != "allow" || a.HookSpecificOutput.UpdatedInput == nil {
		t.Errorf("auto_run: %+v, want allow with the rewritten input", a)
	}

	out, _, code := s.run(t, "", "explain", "git reset --hard")
	if code != 0 || !strings.Contains(out, "redirect would run: git stash push -u") {
		t.Errorf("explain: exit %d, output %s", code, out)
	}
	doc, _, _ := s.run(t, "", "doctor")
	if !strings.Contains(doc, "Risky commands are rewritten") && !strings.Contains(doc, "Redirect is on") {
		t.Errorf("doctor does not report the redirect:\n%s", doc)
	}
}
