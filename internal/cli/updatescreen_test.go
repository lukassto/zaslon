package cli

import (
	"testing"
)

func TestUpdateScreen(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name     string
		tty      bool
		vars     map[string]string
		rich     bool
		width    int
		wantHome string
	}{
		{"colour terminal", true, map[string]string{"TERM": "xterm-256color", "COLUMNS": "100"}, true, 100, "/home/p"},
		{"NO_COLOR falls back to plain", true, map[string]string{"TERM": "xterm-256color", "NO_COLOR": "1"}, false, 0, "/home/p"},
		{"dumb terminal", true, map[string]string{"TERM": "dumb"}, false, 0, "/home/p"},
		{"not a terminal", false, map[string]string{"TERM": "xterm-256color"}, false, 0, "/home/p"},
		{"unreadable width", true, map[string]string{"TERM": "xterm-256color", "COLUMNS": "wide"}, true, 0, "/home/p"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := updateCmd{shared{
				Getenv:   func(k string) string { return tc.vars[k] },
				Platform: Platform{StdoutTTY: tc.tty, Home: "/home/p"},
			}}
			s := c.updateScreen()
			if s.Rich != tc.rich || s.Width != tc.width || s.Home != tc.wantHome || s.Sleep == nil {
				t.Errorf("screen = %+v", s)
			}
		})
	}
}

func TestNotesDoesNotNeedTheWeakeningQuestion(t *testing.T) {
	t.Parallel()
	for args, want := range map[string]bool{"--notes": false, "--yes": true, "--check": false, "": true} {
		var a []string
		if args != "" {
			a = []string{args}
		}
		if got := changesBinary(a); got != want {
			t.Errorf("changesBinary(%v) = %v, want %v", a, got, want)
		}
	}
}
