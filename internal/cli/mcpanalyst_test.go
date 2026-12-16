package cli

import (
	"slices"
	"testing"

	"github.com/lukassto/zaslon/internal/version"
)

func TestMCPAnalystCommand(t *testing.T) {
	t.Parallel()
	const on = "mcp:\n  analyst:\n    enabled: true\n"
	tests := []struct {
		name     string
		config   string
		agent    bool
		args     []string
		wantExit int
		wantErr  string
		wantRun  bool
	}{
		{"off by default", "", false, nil, ExitFail, "mcp.analyst.enabled", false},
		{"switch set to false", "mcp:\n  analyst:\n    enabled: false\n", false, nil, ExitFail, "is off", false},
		{"on and outside an agent", on, false, nil, ExitOK, "", true},
		{"on but inside an agent session", on, true, nil, ExitFail, "agent session", false},
		{"off and inside an agent session", "", true, nil, ExitFail, "agent session", false},
		{"extra argument", on, false, []string{"now"}, ExitUsage, "usage", false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			h := newHarness(t)
			bin := fakeUIBinary(t, h, version.Version)
			host := &fakeUIHost{present: map[string]bool{bin: true}}
			h.env.UI = host
			if tc.config != "" {
				h.setConfig(tc.config)
			}
			if tc.agent {
				h.vars["CLAUDECODE"] = "1"
			}
			if code := h.run(append([]string{"mcp", "analyst"}, tc.args...)...); code != tc.wantExit {
				t.Fatalf("exit %d, want %d: %s", code, tc.wantExit, h.errb.String())
			}
			if tc.wantErr != "" {
				h.mustContain("stderr", h.errb.String(), tc.wantErr)
			}
			if got := len(host.ran) == 1; got != tc.wantRun {
				t.Fatalf("started = %v, want %v (%v)", got, tc.wantRun, host.ran)
			}
			if tc.wantRun {
				for _, want := range []string{"--mcp-analyst", "--state-dir", "--audit-file", "--zaslon-version"} {
					if !slices.Contains(host.ran[0], want) {
						t.Errorf("arguments lack %q: %v", want, host.ran[0])
					}
				}
			}
		})
	}
}

func TestMCPAnalystNeedsTheDashboardBinary(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.env.UI = &fakeUIHost{present: map[string]bool{}}
	h.setConfig("mcp:\n  analyst:\n    enabled: true\n")
	if code := h.run("mcp", "analyst"); code != ExitFail {
		t.Fatalf("exit %d", code)
	}
	h.mustContain("stderr", h.errb.String(), "zaslon ui install")
}
