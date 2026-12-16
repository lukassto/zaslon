package uiapp

import "testing"

func TestSplitFix(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ name, in, command, note string }{
		{"english", "Run `zaslon init`.", "zaslon init", "Run zaslon init."},
		{"russian", "Выполните `zaslon init`.", "zaslon init", "Выполните zaslon init."},
		{"german", "Führe `zaslon init` aus.", "zaslon init", "Führe zaslon init aus."},
		{"first zaslon command wins", "Run `zaslon mcp status`, then `zaslon mcp trust --prune`.", "zaslon mcp status", "Run zaslon mcp status, then zaslon mcp trust --prune."},
		{"example of another tool is no command", "Run `sudo apt-get install bubblewrap`.", "", "Run sudo apt-get install bubblewrap."},
		{"plain sentence", "Update Claude Code.", "", "Update Claude Code."},
		{"empty", "", "", ""},
	} {
		command, note := splitFix(tc.in)
		if command != tc.command || note != tc.note {
			t.Errorf("%s: got %q, %q, want %q, %q", tc.name, command, note, tc.command, tc.note)
		}
	}
}
