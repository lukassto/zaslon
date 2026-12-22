package policy

import "testing"

func TestFoldWindowsPath(t *testing.T) {
	t.Parallel()
	tests := []struct{ in, want string }{
		{`C:\Users\me\.ssh\id_rsa`, "/c/Users/me/.ssh/id_rsa"},
		{`c:/Users/me`, "/c/Users/me"},
		{`C:`, "/c/"},
		{`\\?\C:\Windows\System32`, "/c/Windows/System32"},
		{`\\host\share\dir\f.txt`, "/unc/host/share/dir/f.txt"},
		{`\\?\UNC\host\share\f`, "/unc/host/share/f"},
		{"/home/me/.ssh", "/home/me/.ssh"},
		{`a\b`, `a\b`},
		{"a:b", "a:b"},
		{"relative/x", "relative/x"},
	}
	for _, tt := range tests {
		if got := foldWindowsPath(tt.in); got != tt.want {
			t.Errorf("foldWindowsPath(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestWindowsPathsMatchHomeGlobs(t *testing.T) {
	t.Parallel()
	env := &pathEnv{home: foldWindowsPath(`C:\Users\me`), cwd: "/c/work", fold: true}
	pp := compilePathPat("~/.ssh/**", true)
	for _, p := range []string{`C:\Users\me\.ssh\id_rsa`, `c:\USERS\ME\.SSH\id_rsa`, `D:\Users\bob\.ssh\id_rsa`} {
		if !pp.matches(env.abs(p), env.home, true) {
			t.Errorf("%q does not match ~/.ssh/**", p)
		}
	}
	if pp.matches(env.abs(`C:\Users\me\project\x`), env.home, true) {
		t.Error("a project file matches ~/.ssh/**")
	}
}
