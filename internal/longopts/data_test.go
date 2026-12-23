package longopts

import (
	"slices"
	"testing"
)

func TestEmbeddedDataIsValid(t *testing.T) {
	t.Parallel()
	r := NewDefault()
	if err := r.Validate(); err != nil {
		t.Fatal(err)
	}
	tools, err := r.Tools()
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"git", "npm", "pnpm", "pip", "pip3", "rm", "chmod", "chown", "sed", "tar", "rsync", "wget"} {
		if !slices.Contains(tools, want) {
			t.Errorf("%s is missing from the tools that abbreviate", want)
		}
	}
	for _, refuse := range []string{"curl", "docker", "kubectl", "uv", "yarn"} {
		if slices.Contains(tools, refuse) {
			t.Errorf("%s must read options as written", refuse)
		}
	}
}

// TestEmbeddedExpansions pins the expansions the policy relies on.
func TestEmbeddedExpansions(t *testing.T) {
	t.Parallel()
	r := NewDefault()
	cases := []struct {
		tool string
		args []string
		want string
	}{
		{"git", []string{"push", "--mirr"}, "--mirror"},
		{"git", []string{"push", "--no-verif"}, "--no-verify"},
		{"git", []string{"push", "--delet"}, "--delete"},
		{"git", []string{"push", "--receive"}, "--receive-pack"},
		{"git", []string{"fetch", "--upload"}, "--upload-pack"},
		{"git", []string{"clean", "--forc"}, "--force"},
		{"git", []string{"reset", "--har"}, "--hard"},
		{"git", []string{"commit", "--no-verif"}, "--no-verify"},
		{"git", []string{"config", "--unset-al"}, "--unset-all"},
		{"git", []string{"rebase", "--ex"}, "--exec"},
		{"git", []string{"-C", "x", "worktree", "remove", "--forc"}, "--force"},
		{"npm", []string{"install", "--ignore-scr"}, "--ignore-scripts"},
		{"pnpm", []string{"install", "--ignore-scr"}, "--ignore-scripts"},
		{"pip", []string{"install", "--index-ur"}, "--index-url"},
		{"rm", []string{"--recurs"}, "--recursive"},
		{"chmod", []string{"--recurs"}, "--recursive"},
		{"tar", []string{"--use-compress-pro"}, "--use-compress-program"},
		{"rsync", []string{"--remove-s"}, "--remove-source-files"},
		{"tar", []string{"--to-comm"}, "--to-command"},
		{"wget", []string{"--no-check-cert"}, "--no-check-certificate"},
	}
	for _, tc := range cases {
		s := r.Session(tc.tool, tc.args)
		last := len(tc.args) - 1
		got, certain := s.Expand(last, tc.args[last])
		if len(got) != 1 || got[0] != tc.want || !certain {
			t.Errorf("%s %v: got %v, %v; want %s", tc.tool, tc.args, got, certain, tc.want)
		}
	}
}

// TestGitForceIsAmbiguous documents why --forc is read as every force option.
func TestGitForceIsAmbiguous(t *testing.T) {
	t.Parallel()
	s := NewDefault().Session("git", []string{"push", "--forc"})
	got, certain := s.Expand(1, "--forc")
	if certain || !slices.Contains(got, "--force") || !slices.Contains(got, "--force-with-lease") {
		t.Fatalf("got %v, %v", got, certain)
	}
}
