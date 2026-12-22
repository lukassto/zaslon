package cli

import (
	"strings"
	"testing"
)

func TestDispatch(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		args     []string
		tty      bool
		wantCode int
		wantOut  string
		wantErr  string
	}{
		{"no args piped: usage on stderr", nil, false, 2, "", "usage: zaslon <command>"},
		{"no args terminal: banner then usage", nil, true, 0, "usage: zaslon <command>", ""},
		{"help", []string{"help"}, false, 0, "usage: zaslon <command>", ""},
		{"--help", []string{"--help"}, false, 0, "usage: zaslon <command>", ""},
		{"version", []string{"version"}, false, 0, "zaslon ", ""},
		{"--version alias", []string{"--version"}, false, 0, "zaslon ", ""},
		{"unknown command", []string{"nope"}, false, 2, "", `unknown command "nope"`},
		{"unknown flag", []string{"version", "--x"}, false, 2, "", "usage: zaslon version"},
		{"command -h", []string{"redact", "-h"}, false, 0, "usage: zaslon redact", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			h := newHarness(t)
			h.env.Platform.StdoutTTY = tt.tty
			if got := h.run(tt.args...); got != tt.wantCode {
				t.Fatalf("exit = %d, want %d\nstderr: %s", got, tt.wantCode, h.errb)
			}
			h.mustContain("stdout", h.out.String(), tt.wantOut)
			h.mustContain("stderr", h.errb.String(), tt.wantErr)
		})
	}
}

// The usage text lists every command, and every command has its own usage.
func TestUsageIsAccurate(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	main := h.env.Msg.Text("cli.usage.main")
	for _, name := range Names() {
		if !strings.Contains(main, "\n  "+name+" ") {
			t.Errorf("the main usage does not list %q", name)
		}
		key := "cli.usage." + strings.ReplaceAll(name, "-", "_")
		got := h.env.Msg.Text(key)
		if strings.HasPrefix(got, "[missing") || !strings.Contains(got, "zaslon "+name) {
			t.Errorf("%s: %q", key, got)
		}
	}
	// And the other way round: every command of the usage exists.
	for _, line := range strings.Split(main, "\n") {
		if strings.HasPrefix(line, "  ") && !strings.HasPrefix(line, "   ") && strings.TrimSpace(line) != "" {
			name := strings.Fields(line)[0]
			found := false
			for _, n := range Names() {
				found = found || n == name
			}
			if !found && !strings.HasPrefix(line, "  Run") {
				t.Errorf("the main usage lists %q, which is not a command", name)
			}
		}
	}
}

func TestEveryCommandHelpAndBadFlag(t *testing.T) {
	t.Parallel()
	for _, name := range Names() {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			h := newHarness(t)
			if code := h.run(name, "-h"); code != 0 || !strings.Contains(h.out.String(), "usage: zaslon "+name) {
				t.Errorf("-h: code %d, out %q", code, h.out.String())
			}
			if name == "config" || name == "audit" {
				return // these take a subcommand first
			}
			if code := h.run(name, "--no-such-flag"); code != 2 || !strings.Contains(h.errb.String(), "usage: zaslon "+name) {
				t.Errorf("bad flag: code %d, err %q", code, h.errb.String())
			}
		})
	}
}
