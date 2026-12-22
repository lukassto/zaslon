package policy

import (
	"strings"
	"testing"
)

func TestPathPatterns(t *testing.T) {
	t.Parallel()
	tests := []struct {
		pat, path string
		fold      bool
		want      bool
	}{
		{"~/.ssh/**", "/home/u/.ssh/id_rsa", false, true},
		{"~/.ssh/**", "/home/u/.ssh", false, true},
		{"~/.ssh/**", "/home/other/.ssh/id_rsa", false, true},
		{"~/.ssh/**", "/work/.ssh/id_rsa", false, false},
		{"~/.zshrc", "/root/.zshrc", false, true},
		{".claude/settings*.json", "/work/proj/.claude/settings.local.json", false, true},
		{".claude/settings*.json", "/work/proj/.claude/other.json", false, false},
		{"CLAUDE.md", "/a/b/CLAUDE.md", false, true},
		{"CLAUDE.md", "/a/b/claude.md", false, false},
		{"CLAUDE.md", "/a/b/claude.md", true, true},
		{"/etc/profile.d/**", "/etc/profile.d/x.sh", false, true},
		{"/etc/profile", "/etc/profile.d/x.sh", false, false},
		{".git/hooks/**", "/p/.git/hooks/pre-commit", false, true},
		{"**/x", "/x", false, true},
	}
	for _, tc := range tests {
		pp := compilePathPat(tc.pat, tc.fold)
		if got := pp.matches(tc.path, testHome, tc.fold); got != tc.want {
			t.Errorf("%q matches %q = %v, want %v", tc.pat, tc.path, got, tc.want)
		}
	}
}

func TestWildMatch(t *testing.T) {
	t.Parallel()
	tests := []struct {
		pat, s string
		want   bool
	}{
		{"*", "", true},
		{"*", "abc", true},
		{"a*c", "abc", true},
		{"a*c", "ac", true},
		{"a*c", "ab", false},
		{"a?c", "abc", true},
		{"a?c", "ac", false},
		{"*a*b*", "xxaxxbxx", true},
		{"*a*b*", "xxbxxaxx", false},
		{"of=/dev/*", "of=/dev/sda", true},
		{"", "", true},
		{"", "a", false},
		{"abc", "abc", true},
		{"abc", "abd", false},
		{"**", "x", true},
		{"a*", "a", true},
	}
	for _, tc := range tests {
		if got := wildMatch(tc.pat, tc.s); got != tc.want {
			t.Errorf("wildMatch(%q, %q) = %v, want %v", tc.pat, tc.s, got, tc.want)
		}
	}
}

// TestWildMatchIsLinear guards against exponential backtracking on hostile patterns.
func TestWildMatchIsLinear(t *testing.T) {
	t.Parallel()
	pat := "*a*a*a*a*a*a*a*a*a*a*a*a*a*b"
	s := strings.Repeat("a", 5000)
	if wildMatch(pat, s) {
		t.Error("unexpected match")
	}
}
