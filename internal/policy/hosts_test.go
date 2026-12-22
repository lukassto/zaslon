package policy

import "testing"

func TestHostOf(t *testing.T) {
	t.Parallel()
	tests := []struct {
		tok  string
		bare bool
		want string
		ok   bool
	}{
		{"https://Example.COM/x", false, "example.com", true},
		{"http://localhost:8080/", false, "localhost", true},
		{"http://[::1]:80/", false, "::1", true},
		{"http://2852039166/", false, "169.254.169.254", true},
		{"http://0xa9fea9fe/", false, "169.254.169.254", true},
		{"http://0251.0376.0251.0376/", false, "169.254.169.254", true},
		{"http://169.254.169.254./", false, "169.254.169.254", true},
		{"http://[::ffff:169.254.169.254]/", false, "169.254.169.254", true},
		{"user@host.example:/srv", false, "host.example", true},
		{"git@github.com:org/repo.git", false, "github.com", true},
		{"file=@report.pdf", false, "", false},
		{"example.com", false, "", false},
		{"example.com", true, "example.com", true},
		{"example.com:8080/path", true, "example.com", true},
		{"TCP:localhost:80", true, "localhost", true},
		{"9000", true, "", false},
		{"-x", true, "", false},
		{"", true, "", false},
		{"a b", true, "", false},
	}
	for _, tc := range tests {
		got, ok := hostOf(tc.tok, tc.bare)
		if ok != tc.ok || got != tc.want {
			t.Errorf("hostOf(%q, %v) = %q, %v, want %q, %v", tc.tok, tc.bare, got, ok, tc.want, tc.ok)
		}
	}
}
