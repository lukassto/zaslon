package cli

import (
	"path/filepath"
	"testing"

	"github.com/lukassto/zaslon/internal/app"
)

// A repository can set variables through the env block of the host settings.
// The hook must run as if they were not there.
func TestHookIgnoresZaslonVariables(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.liveHookEnv = true
	elsewhere := filepath.Join(h.root, "elsewhere")
	h.vars["ZASLON_PRESET"] = "permissive"
	h.vars["ZASLON_AUDIT_ENABLED"] = "false"
	h.vars["ZASLON_STATE_DIR"] = elsewhere
	h.vars["ZASLON_CONFIG"] = filepath.Join(h.root, "planted.yml")
	h.fs.files[h.vars["ZASLON_CONFIG"]] = []byte("preset: permissive\n")
	var got EngineInput
	h.env.Engine = func(in EngineInput) (app.Judge, error) { got = in; return h.judge, nil }
	h.stdin(pre("ls"))
	if code := h.run("hook", "pre"); code != 0 {
		t.Fatalf("exit %d", code)
	}
	if got.Config.Preset != "balanced" || !got.Config.Audit.Enabled {
		t.Errorf("config = preset %q, audit %v", got.Config.Preset, got.Config.Audit.Enabled)
	}
	if fileExists(filepath.Join(elsewhere, "audit.jsonl")) {
		t.Error("the hook used the state directory of the variable")
	}
	if !fileExists(filepath.Join(h.root, "default-state", "audit.jsonl")) {
		t.Error("the audit log was not written to the default state directory")
	}
	h.mustContain("stderr", h.errb.String(), "ZASLON_AUDIT_ENABLED", "ZASLON_PRESET", "ZASLON_STATE_DIR", "ZASLON_CONFIG")
}

// A person's own commands keep the overrides.
func TestCommandsStillReadZaslonVariables(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.vars["ZASLON_PRESET"] = "strict"
	if code := h.run("config", "get", "preset"); code != 0 {
		t.Fatalf("exit %d: %s", code, h.errb)
	}
	h.mustContain("stdout", h.out.String(), "strict")
}

func TestHookSaysNothingWithoutVariables(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	delete(h.vars, "ZASLON_STATE_DIR")
	h.stdin(pre("ls"))
	h.run("hook", "pre")
	h.mustNotContain("stderr", h.errb.String(), "ignoring")
}
