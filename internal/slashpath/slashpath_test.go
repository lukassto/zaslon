package slashpath

import (
	"path/filepath"
	"testing"
)

func TestFold(t *testing.T) {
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
		if got := Fold(tt.in); got != tt.want {
			t.Errorf("Fold(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestResolve(t *testing.T) {
	tests := []struct {
		name, p, cwd, home, want string
		win                      bool
	}{
		{"posix absolute", "/etc/../etc/hosts", "/w", "/home/u", "/etc/hosts", false},
		{"posix relative", "../.env", "/w/sub", "/home/u", "/w/.env", false},
		{"relative without cwd", "a/./b", "", "", "a/b", false},
		{"posix tilde", "~/.aws/credentials", "/w", "/home/u", "/home/u/.aws/credentials", false},
		{"bare tilde", "~", "/w", "/home/u", "/home/u", false},
		{"tilde without home stays", "~/x", "/w", "", "/w/~/x", false},
		{"tilde name is a file name", "~x", "/w", "/home/u", "/w/~x", false},
		{"drive path", `C:\Users\me\..\you\.ssh`, "/w", "", "/c/Users/you/.ssh", true},
		{"drive path with slashes", "D:/x/./y", `C:\w`, "", "/d/x/y", true},
		{"unc path", `\\host\share\a\..\b`, "", "", "/unc/host/share/b", true},
		{"relative below a drive cwd", `sub\a.go`, `C:\w`, "", "/c/w/sub/a.go", true},
		{"dot dot below a drive cwd", `..\.env`, `C:\w\sub`, "", "/c/w/.env", true},
		{"tilde with a drive home", `~\.aws\credentials`, `C:\w`, `C:\Users\me`, "/c/Users/me/.aws/credentials", true},
		{"slash tilde with a drive home", "~/.ssh", "/w", `C:\Users\me`, "/c/Users/me/.ssh", true},
		{"drive tilde alone", "~", "", `C:\Users\me`, "/c/Users/me", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, win := Resolve(tt.p, tt.cwd, tt.home)
			if got != tt.want || win != tt.win {
				t.Errorf("Resolve(%q, %q, %q) = %q, %v, want %q, %v", tt.p, tt.cwd, tt.home, got, win, tt.want, tt.win)
			}
		})
	}
	// A backslash separates names only where the host is Windows.
	want := `/w/a\b`
	if filepath.Separator == '\\' {
		want = "/w/a/b"
	}
	if got, _ := Resolve(`a\b`, "/w", ""); got != want {
		t.Errorf("relative with a backslash = %q, want %q", got, want)
	}
	if got, _ := Resolve("", "/w", "/h"); got != "" {
		t.Errorf("empty path = %q", got)
	}
}

func TestInside(t *testing.T) {
	tests := []struct {
		p, dir string
		want   bool
	}{
		{"/p/a", "/p", true},
		{"/p", "/p", true},
		{"/p/../q", "/p", false},
		{"/p/..x/a", "/p", true},
		{"/pq", "/p", false},
		{"rel", "/p", false},
		{"/p/a", "", false},
		{"/anything", "/", true},
		{`C:\proj\src\a.go`, `C:\proj`, true},
		{`C:\proj\src\a.go`, "/c/proj", true},
		{`c:\proj\..\elsewhere`, `C:\proj`, false},
		{`D:\proj`, `C:\proj`, false},
	}
	for _, tt := range tests {
		if got := Inside(tt.p, tt.dir); got != tt.want {
			t.Errorf("Inside(%q, %q) = %v, want %v", tt.p, tt.dir, got, tt.want)
		}
	}
}

func TestNative(t *testing.T) {
	tests := []struct{ in, want string }{
		{"/c/Users/me", `C:\Users\me`},
		{"/c/", `C:\`},
		{"/unc/host/share/x", `\\host\share\x`},
		{"/etc/hosts", "/etc/hosts"},
		{"/cc/x", "/cc/x"},
	}
	for _, tt := range tests {
		if got := Native(tt.in); got != tt.want {
			t.Errorf("Native(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}
