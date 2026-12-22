package policy

import "testing"

func TestAnchoredPattern(t *testing.T) {
	t.Parallel()
	env := &pathEnv{cwd: "/work/proj"}
	tests := []struct {
		pattern string
		paths   []string
		want    string
	}{
		{"**/Dockerfile*", nil, "/work/proj/**/Dockerfile*"},
		{"**/Dockerfile*", []string{"/work/proj/docker"}, "/work/proj/docker/**/Dockerfile*"},
		{"../**/id_rsa", nil, "/work/**/id_rsa"},
		{"/etc/**", []string{"/work/proj"}, "/etc/**"},
		{"~/.ssh/*", nil, "~/.ssh/*"},
		{"$HOME/*", nil, "$HOME/*"},
	}
	for _, tc := range tests {
		if got := anchoredPattern(tc.pattern, tc.paths, env); got != tc.want {
			t.Errorf("anchoredPattern(%q, %v) = %q, want %q", tc.pattern, tc.paths, got, tc.want)
		}
	}
	if got := anchoredPattern("*.go", nil, &pathEnv{}); got != "*.go" {
		t.Errorf("without a base the pattern stays as written, got %q", got)
	}
}
