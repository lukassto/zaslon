package stepstest

import "testing"

func TestScreen(t *testing.T) {
	tests := []struct {
		name, in, want string
	}{
		{"plain lines", "a\nb\n", "a\nb"},
		{"colour and cursor are dropped", "\x1b[?25l\x1b[33mx\x1b[0m\n\x1b[?25h", "x"},
		{"cursor up rewrites a line", "one\ntwo\n\x1b[2A\x1b[2Kuno\n", "uno\ntwo"},
		{"unfinished sequence is not a crash", "a\x1b[3", "a"},
		{"cursor never leaves the top", "a\n\x1b[9A\x1b[2Kb\n", "b"},
	}
	for _, tc := range tests {
		if got := Screen(tc.in); got != tc.want {
			t.Errorf("%s: got %q, want %q", tc.name, got, tc.want)
		}
	}
	if Lines("a", "b") != "a\nb" {
		t.Error("Lines")
	}
}
