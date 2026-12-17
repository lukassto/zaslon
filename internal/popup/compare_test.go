//go:build !windows

// Uses the rig of app_test.go, which needs a POSIX host.

package popup

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lukassto/zaslon/internal/popup/conf"
	"github.com/lukassto/zaslon/internal/popup/look"
	"github.com/lukassto/zaslon/internal/popup/window"
)

// TestWriteComparison renders the window for the hook inputs in
// $ZASLON_POPUP_COMPARE_DIR/inputs with the real decision path, offscreen (a
// dry run: no window on screen, no input), so the result can be put next to the
// pages the Python project renders from the same inputs. It runs only when the
// variable is set.
func TestWriteComparison(t *testing.T) {
	dir := os.Getenv("ZASLON_POPUP_COMPARE_DIR")
	if dir == "" {
		t.Skip("set ZASLON_POPUP_COMPARE_DIR to write the comparison")
	}
	inputs, err := filepath.Glob(filepath.Join(dir, "inputs", "*.json"))
	if err != nil || len(inputs) == 0 {
		t.Fatalf("no inputs in %s: %v", dir, err)
	}
	out := filepath.Join(dir, "go")
	if err := os.MkdirAll(out, 0o750); err != nil {
		t.Fatal(err)
	}
	script, err := window.ScriptPath(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	cfg, tok := mustConfig(t)
	for _, in := range inputs {
		name := strings.TrimSuffix(filepath.Base(in), ".json")
		raw, rerr := os.ReadFile(in)
		if rerr != nil {
			t.Fatal(rerr)
		}
		r := newRig(t)
		r.env.Home = filepath.Join(dir, "home")
		project := filepath.Join(r.env.Home, "demo")
		r.hookRaw(strings.ReplaceAll(string(raw), "__PROJECT__", project))
		if len(r.runner.calls) != 1 {
			t.Fatalf("%s: %d windows", name, len(r.runner.calls))
		}
		payload, perr := window.BuildPayload(r.runner.calls[0], window.NewStyle(cfg, tok, nil), cfg.Popup.WaitSeconds, true)
		if perr != nil {
			t.Fatal(perr)
		}
		renderBoth(t, script, filepath.Join(out, name), payload)
	}
}

// renderBoth writes the question state and the reminder state of one payload.
func renderBoth(t *testing.T, script, base string, payload map[string]any) {
	t.Helper()
	for state, suffix := range map[string]string{"": "", "reminder": "-reminder"} {
		p := map[string]any{}
		for k, v := range payload {
			p[k] = v
		}
		if state != "" {
			p["debug_state"] = state
		}
		raw, err := json.Marshal(p)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(base+suffix+".json", raw, 0o600); err != nil {
			t.Fatal(err)
		}
		p["render_png"] = base + suffix + ".png"
		raw, err = json.Marshal(p)
		if err != nil {
			t.Fatal(err)
		}
		cmd := exec.CommandContext(context.Background(), "/usr/bin/osascript", "-l", "JavaScript", script, string(raw))
		if res, rerr := cmd.CombinedOutput(); rerr != nil || strings.TrimSpace(string(res)) != "dry" {
			t.Fatalf("%s: %v %s", base, rerr, res)
		}
	}
}

func mustConfig(t *testing.T) (conf.Config, *look.Tokens) {
	t.Helper()
	cfg, err := conf.Load(nil)
	if err != nil {
		t.Fatal(err)
	}
	tok, err := look.Load(nil)
	if err != nil {
		t.Fatal(err)
	}
	return cfg, tok
}
