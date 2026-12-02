package secrets

import (
	"path/filepath"
	"slices"
	"testing"
)

func TestPatternDir(t *testing.T) {
	tests := []struct {
		pat, want string
		ok        bool
	}{
		{"~/.aws/credentials", ".aws", true},
		{"~/.aws/sso/cache/**", ".aws/sso/cache", true},
		{"~/.ssh/id_*", ".ssh", true},
		{"~/.npmrc", "", false},
		{"~/.a*/credentials", "", false},
		{"/etc/shadow", "", false},
		{"~/**", "", false},
	}
	for _, tt := range tests {
		got, ok := patternDir(tt.pat)
		if got != tt.want || ok != tt.ok {
			t.Errorf("%s: got %q %v", tt.pat, got, ok)
		}
	}
}

func TestCredentialDirsComeFromTheCatalogue(t *testing.T) {
	r, err := New(Options{})
	if err != nil {
		t.Fatal(err)
	}
	home := filepath.FromSlash("/home/u")
	dirs := r.CredentialDirs(home)
	for _, want := range []string{".aws", ".ssh", ".kube", ".docker"} {
		if !slices.Contains(dirs, filepath.Join(home, want)) {
			t.Errorf("%s is missing from %v", want, dirs)
		}
	}
	if slices.Contains(dirs, home) {
		t.Error("the home directory is no credential directory")
	}
	if !slices.IsSorted(dirs) {
		t.Error("not sorted")
	}
	if got := r.CredentialDirs(""); got != nil {
		t.Errorf("no home, got %v", got)
	}
}
