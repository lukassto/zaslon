package policy

import (
	"slices"
	"testing"

	"github.com/lukassto/zaslon/internal/shell"
)

func TestFilterValuesAreNoReads(t *testing.T) {
	t.Parallel()
	d, err := newAccessData(generatedAccess())
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name string
		cmd  shell.Command
		want []string
	}{
		{"grep include", shell.Command{Name: "grep", Args: []string{"-r", "tok", ".", "--include=*.json"}}, []string{"."}},
		{"grep include twin", shell.Command{Name: "grep", Args: []string{"-r", "tok", "client_secret_1.json"}}, []string{"client_secret_1.json"}},
		{"rg glob value", shell.Command{Name: "rg", Args: []string{"-g", "*.json", "tok", "src"}}, []string{"src"}},
		{"rg glob attached", shell.Command{Name: "rg", Args: []string{"--glob=*.json", "tok", "src"}}, []string{"src"}},
		{"find name", shell.Command{Name: "find", Args: []string{".", "-name", "client_secret*.json", "-exec", "cat", "{}", "+"}}, []string{".", "cat", "{}", "+"}},
		{"find lists", shell.Command{Name: "find", Args: []string{"/home/u/.claude/projects", "-name", "*.jsonl"}}, nil},
		{"ls-files pathspec", shell.Command{Name: "git", Args: []string{"ls-files", "*.json"}}, []string{"ls-files"}},
		{"ls-files exclude-from reads", shell.Command{Name: "git", Args: []string{"ls-files", "--exclude-from=/home/u/.netrc"}}, []string{"ls-files", "/home/u/.netrc"}},
		{"git diff keeps its paths", shell.Command{Name: "git", Args: []string{"diff", "client_secret_1.json"}}, []string{"diff", "client_secret_1.json"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var got []string
			for _, a := range commandAccesses(&tc.cmd, d, 4096) {
				got = append(got, a.path)
			}
			if !slices.Equal(got, tc.want) {
				t.Errorf("paths = %q, want %q", got, tc.want)
			}
		})
	}
}
