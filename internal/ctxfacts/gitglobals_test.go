package ctxfacts

import "testing"

func TestApplyGitGlobals(t *testing.T) {
	w := GitWords{
		ValueFlags: []string{"-C", "-c", "--git-dir", "--work-tree"},
		DirFlag:    "-C", GitDirFlag: "--git-dir", WorkTreeFlag: "--work-tree",
	}
	tests := []struct {
		name                  string
		args                  []string
		dir, gitDir, workTree string
	}{
		{"none", []string{"status"}, "/w", "", ""},
		{"-C relative", []string{"-C", "sub", "status"}, "/w/sub", "", ""},
		{"-C chain", []string{"-C", "/a", "-C", "b", "status"}, "/a/b", "", ""},
		{"skips -c value", []string{"-c", "x=y", "-C", "/r", "status"}, "/r", "", ""},
		{"git-dir inline", []string{"--git-dir=/r/.git", "status"}, "/w", "/r/.git", ""},
		{"work-tree moves dir", []string{"--git-dir", "/r/.git", "--work-tree=/r", "status"}, "/r", "/r/.git", "/r"},
		{"options after the verb are not global", []string{"status", "-C", "/x"}, "/w", "", ""},
	}
	for _, tt := range tests {
		r := Request{Dir: "/w", Args: tt.args}
		r.ApplyGitGlobals(w)
		if r.Dir != tt.dir || r.GitDir != tt.gitDir || r.WorkTree != tt.workTree {
			t.Errorf("%s: got %q %q %q", tt.name, r.Dir, r.GitDir, r.WorkTree)
		}
	}
}
